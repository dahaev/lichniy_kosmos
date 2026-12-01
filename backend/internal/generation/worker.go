package generation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Illustration size (§13.5).
const (
	IllustrationWidth  = 1024
	IllustrationHeight = 1536
)

// Step error codes (generation.steps.last_error_code), for the owner CLI.
const (
	errProviderUncertain = "provider_uncertain"
	errResultWrite       = "result_write_failed"
	errInvalidResponse   = "invalid_response"
	errShortResponse     = "short_response"
	errLongResponse      = "long_response"
	errInterrupted       = "interrupted_during_call"
	errNoReading         = "reading_missing"
)

// Blobs stores raw answers and illustrations; artifacts.BlobStore satisfies it.
type Blobs interface {
	Put(data []byte) (string, error)
	Get(sha string) ([]byte, error)
}

// WorkerConfig tunes the worker loop.
type WorkerConfig struct {
	// Owner names this worker in leases.
	Owner string
	// CallTimeout bounds one provider call; the lease is CallTimeout + LeaseMargin.
	CallTimeout time.Duration
	LeaseMargin time.Duration
	// Poll is the idle wait between queue checks.
	Poll time.Duration
	// RetryPause delays the one automatic retry after a rate limit (§13.4).
	RetryPause time.Duration
	// RecoverEvery is how often expired leases are recovered (§13.3).
	RecoverEvery time.Duration
}

// Worker processes generation steps one at a time (§13.3). Several workers
// are safe: steps are claimed with SKIP LOCKED and leases.
type Worker struct {
	pool     *pgxpool.Pool
	provider Provider
	blobs    Blobs
	cfg      WorkerConfig
	now      func() time.Time
	log      *slog.Logger
}

// NewWorker returns a worker.
func NewWorker(pool *pgxpool.Pool, p Provider, blobs Blobs, cfg WorkerConfig, now func() time.Time, log *slog.Logger) *Worker {
	return &Worker{pool: pool, provider: p, blobs: blobs, cfg: cfg, now: now, log: log}
}

// Run processes the queue until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	w.log.Info("generation worker started", slog.String("provider", w.provider.Name()), slog.String("owner", w.cfg.Owner))
	var lastRecover time.Time
	for ctx.Err() == nil {
		if w.now().Sub(lastRecover) >= w.cfg.RecoverEvery {
			if n, err := w.Recover(ctx); err != nil {
				w.log.Error("generation recovery failed", slog.Any("error", err))
			} else if n > 0 {
				w.log.Warn("generation recovered expired leases", slog.Int("steps", n))
			}
			lastRecover = w.now()
		}
		worked, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.Error("generation step failed", slog.Any("error", err))
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(w.cfg.Poll):
		}
	}
	w.log.Info("generation worker stopped")
}

type step struct {
	id, orderID, kind string
	attempts          int
}

// RunOnce claims and processes one queued step; false when there was none.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	now := w.now()
	var s step
	err := w.pool.QueryRow(ctx, `
		UPDATE generation.steps s
		SET state = 'running', lease_owner = $1, lease_until = $2, attempts = s.attempts + 1, updated_at = $3
		WHERE s.id = (
			SELECT st.id FROM generation.steps st JOIN generation.jobs j ON j.order_id = st.order_id
			WHERE st.state = 'queued' AND st.run_after <= $3 AND j.enabled
			  AND NOT (SELECT paused FROM generation.queue_state)
			ORDER BY st.run_after, st.id
			LIMIT 1
			FOR UPDATE OF st SKIP LOCKED)
		RETURNING s.id, s.order_id, s.kind, s.attempts`,
		w.cfg.Owner, now.Add(w.cfg.CallTimeout+w.cfg.LeaseMargin), now).Scan(&s.id, &s.orderID, &s.kind, &s.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("generation: claim step: %w", err)
	}
	w.log.Info("generation step claimed", slog.String("order_id", s.orderID), slog.String("kind", s.kind), slog.Int("attempt", s.attempts))
	return true, w.process(ctx, s)
}

func (w *Worker) process(ctx context.Context, s step) error {
	// §13.3 step 3: an accepted result finishes the step without a call.
	done, err := w.hasResult(ctx, s)
	if err != nil {
		return err
	}
	if done {
		return w.accept(ctx, s, "", func(pgx.Tx) error { return nil })
	}

	var facts json.RawMessage
	if err := w.pool.QueryRow(ctx, `SELECT input FROM generation.jobs WHERE order_id = $1`, s.orderID).Scan(&facts); err != nil {
		return fmt.Errorf("generation: job input: %w", err)
	}
	req := Request{Purpose: PurposeReading, Facts: facts}
	if s.kind == KindIllustration {
		req.Purpose = PurposeIllustration
		err := w.pool.QueryRow(ctx, `SELECT content->>'visual_concept' FROM generation.readings WHERE order_id = $1`,
			s.orderID).Scan(&req.VisualConcept)
		if errors.Is(err, pgx.ErrNoRows) {
			return w.stop(ctx, s, StateNeedsReview, errNoReading)
		}
		if err != nil {
			return fmt.Errorf("generation: visual concept: %w", err)
		}
	}

	callID, raw, err := w.callOrResume(ctx, s, req)
	if err != nil || raw == nil {
		return err
	}
	if s.kind == KindIllustration {
		return w.finishIllustration(ctx, s, callID, raw)
	}
	return w.finishReading(ctx, s, req, callID, raw)
}

// callOrResume reuses a saved raw answer of an unfinished call (the process
// stopped before its transaction) or makes one reserved call. A nil answer
// means the step has already been moved to its stop state.
func (w *Worker) callOrResume(ctx context.Context, s step, req Request) (string, []byte, error) {
	var callID, purpose, sha string
	err := w.pool.QueryRow(ctx, `
		SELECT id, purpose, raw_sha256 FROM generation.provider_calls
		WHERE step_id = $1 AND state = 'started' AND raw_sha256 IS NOT NULL
		ORDER BY started_at DESC LIMIT 1`, s.id).Scan(&callID, &purpose, &sha)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return "", nil, fmt.Errorf("generation: saved answer: %w", err)
	default:
		raw, err := w.blobs.Get(sha)
		if err != nil {
			return "", nil, w.uncertain(ctx, s, callID, errResultWrite)
		}
		w.log.Info("generation reuses a saved answer", slog.String("order_id", s.orderID),
			slog.String("kind", s.kind), slog.String("purpose", purpose))
		return callID, raw, nil
	}
	return w.call(ctx, s, req)
}

// call is the reservation protocol of one paid call (§13.3 steps 4–7).
func (w *Worker) call(ctx context.Context, s step, req Request) (string, []byte, error) {
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM generation.provider_calls WHERE step_id = $1`,
		s.id).Scan(&req.PriorCalls); err != nil {
		return "", nil, fmt.Errorf("generation: prior calls: %w", err)
	}
	callID := uuid.NewV7().String()
	fingerprint, err := json.Marshal(struct {
		Purpose, VisualConcept string
		Facts, Draft           json.RawMessage
	}{req.Purpose, req.VisualConcept, req.Facts, req.Draft})
	if err != nil {
		return "", nil, fmt.Errorf("generation: request fingerprint: %w", err)
	}
	sum := sha256.Sum256(fingerprint)
	// The reservation is committed before the call (§13.3 step 4).
	if _, err := w.pool.Exec(ctx, `
		INSERT INTO generation.provider_calls (id, step_id, purpose, provider, model, request_sha256, state, started_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'started', $7)`,
		callID, s.id, req.Purpose, w.provider.Name(), w.provider.Model(), sum[:], w.now()); err != nil {
		return "", nil, fmt.Errorf("generation: reserve call: %w", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, w.cfg.CallTimeout)
	raw, callErr := w.provider.Generate(callCtx, req)
	cancel()

	if callErr != nil {
		var refusal *Refusal
		if errors.As(callErr, &refusal) {
			return "", nil, w.refused(ctx, s, callID, refusal)
		}
		w.log.Warn("generation call outcome unknown", slog.String("order_id", s.orderID), slog.Any("error", callErr))
		return "", nil, w.uncertain(ctx, s, callID, errProviderUncertain)
	}
	// §13.3 step 5: the raw answer is durable before anything refers to it.
	sha, err := w.blobs.Put(raw)
	if err == nil {
		_, err = w.pool.Exec(ctx, `UPDATE generation.provider_calls SET raw_sha256 = $2 WHERE id = $1`, callID, sha)
	}
	if err != nil {
		w.log.Error("generation raw answer not saved", slog.String("order_id", s.orderID), slog.Any("error", err))
		return "", nil, w.uncertain(ctx, s, callID, errResultWrite)
	}
	return callID, raw, nil
}

func (w *Worker) finishReading(ctx context.Context, s step, req Request, callID string, raw []byte) error {
	doc, words, err := ParseReading(raw, req.Facts)
	if errors.Is(err, ErrReadingShort) {
		var purpose string
		if qerr := w.pool.QueryRow(ctx, `SELECT purpose FROM generation.provider_calls WHERE id = $1`, callID).Scan(&purpose); qerr != nil {
			return fmt.Errorf("generation: call purpose: %w", qerr)
		}
		if purpose == PurposeReading {
			// One bounded expansion with its own reservation (§13.4).
			if err := w.closeCall(ctx, callID, "succeeded", errShortResponse); err != nil {
				return err
			}
			w.log.Info("generation reading short, expanding", slog.String("order_id", s.orderID), slog.Int("words", words))
			exp := req
			exp.Purpose, exp.Draft = PurposeExpansion, raw
			expID, expRaw, err := w.call(ctx, s, exp)
			if err != nil || expRaw == nil {
				return err
			}
			callID, raw = expID, expRaw
			doc, words, err = ParseReading(raw, req.Facts)
			if err == nil {
				return w.acceptReading(ctx, s, callID, doc, words, raw)
			}
		}
	}
	if err != nil {
		code := errInvalidResponse
		switch {
		case errors.Is(err, ErrReadingShort):
			code = errShortResponse
		case errors.Is(err, ErrReadingLong):
			code = errLongResponse
		}
		// The answer was paid for: the owner decides about a repeat (§13.4).
		w.log.Warn("generation reading rejected by the validator", slog.String("order_id", s.orderID), slog.Any("error", err))
		if cerr := w.closeCall(ctx, callID, "succeeded", code); cerr != nil {
			return cerr
		}
		return w.stop(ctx, s, StateNeedsReview, code)
	}
	return w.acceptReading(ctx, s, callID, doc, words, raw)
}

func (w *Worker) acceptReading(ctx context.Context, s step, callID string, doc ReadingDocument, words int, raw []byte) error {
	return w.accept(ctx, s, callID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO generation.readings (order_id, schema_version, word_count, content, created_at)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (order_id) DO NOTHING`,
			s.orderID, doc.SchemaVersion, words, raw, w.now())
		return err
	})
}

func (w *Worker) finishIllustration(ctx context.Context, s step, callID string, raw []byte) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != IllustrationWidth || cfg.Height != IllustrationHeight {
		w.log.Warn("generation illustration rejected", slog.String("order_id", s.orderID), slog.Any("error", err),
			slog.Int("width", cfg.Width), slog.Int("height", cfg.Height))
		if cerr := w.closeCall(ctx, callID, "succeeded", errInvalidResponse); cerr != nil {
			return cerr
		}
		return w.stop(ctx, s, StateNeedsReview, errInvalidResponse)
	}
	sum := sha256.Sum256(raw)
	sha := fmt.Sprintf("%x", sum)
	return w.accept(ctx, s, callID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO generation.illustrations (order_id, blob_sha256, width, height, created_at)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (order_id) DO NOTHING`,
			s.orderID, sha, cfg.Width, cfg.Height, w.now())
		return err
	})
}

var errLeaseLost = errors.New("generation: lease lost")

// accept stores the result, closes the call and the step and queues the
// next step, all in one transaction (§13.3 step 5).
func (w *Worker) accept(ctx context.Context, s step, callID string, save func(pgx.Tx) error) error {
	now := w.now()
	err := postgres.WithTx(ctx, w.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE generation.steps SET state = 'succeeded', lease_owner = NULL, lease_until = NULL,
			       last_error_code = NULL, updated_at = $3
			WHERE id = $1 AND state = 'running' AND lease_owner = $2`, s.id, w.cfg.Owner, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errLeaseLost
		}
		if callID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE generation.provider_calls SET state = 'succeeded', finished_at = $2 WHERE id = $1`, callID, now); err != nil {
				return err
			}
		}
		if err := save(tx); err != nil {
			return err
		}
		if s.kind == KindReading {
			_, err = tx.Exec(ctx, `
				UPDATE generation.steps SET state = 'queued', run_after = $2, updated_at = $2
				WHERE order_id = $1 AND kind = 'illustration' AND state = 'pending'`, s.orderID, now)
		}
		return err
	})
	if errors.Is(err, errLeaseLost) {
		w.log.Warn("generation lease lost before acceptance", slog.String("order_id", s.orderID), slog.String("kind", s.kind))
		return nil
	}
	if err != nil {
		// A failed result write after a paid answer is a review case (§13.4).
		w.log.Error("generation result not saved", slog.String("order_id", s.orderID), slog.Any("error", err))
		if callID == "" {
			return fmt.Errorf("generation: accept: %w", err)
		}
		return w.uncertain(ctx, s, callID, errResultWrite)
	}
	w.log.Info("generation step succeeded", slog.String("order_id", s.orderID), slog.String("kind", s.kind))
	return nil
}

// refused closes a definite refusal and moves the step by §13.4.
func (w *Worker) refused(ctx context.Context, s step, callID string, r *Refusal) error {
	w.log.Warn("generation call refused", slog.String("order_id", s.orderID), slog.String("code", r.Code))
	if err := w.closeCall(ctx, callID, "failed_definitive", r.Code); err != nil {
		return err
	}
	switch r.Kind {
	case RefusalRateLimited:
		if s.attempts < 2 {
			return w.retryLater(ctx, s, r.Code)
		}
		return w.stop(ctx, s, StateFailedRetryable, r.Code)
	case RefusalConfig:
		return postgres.WithTx(ctx, w.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE generation.queue_state SET paused = true, reason = $1, updated_at = $2`,
				r.Code, w.now()); err != nil {
				return err
			}
			w.log.Error("generation queue paused: provider configuration refusal", slog.String("code", r.Code))
			return w.stopTx(ctx, tx, s, StatePaused, r.Code)
		})
	default:
		return w.stop(ctx, s, StateFailedRetryable, r.Code)
	}
}

// uncertain is the dark zone: the call may have been paid, so the step
// waits for the owner and is never repeated automatically (§13.3 step 7).
func (w *Worker) uncertain(ctx context.Context, s step, callID, code string) error {
	if err := w.closeCall(ctx, callID, "uncertain", code); err != nil {
		return err
	}
	return w.stop(ctx, s, StateNeedsReview, code)
}

func (w *Worker) closeCall(ctx context.Context, callID, state, code string) error {
	_, err := w.pool.Exec(ctx, `
		UPDATE generation.provider_calls SET state = $2, error_code = NULLIF($3, ''), finished_at = $4 WHERE id = $1`,
		callID, state, code, w.now())
	if err != nil {
		return fmt.Errorf("generation: close call: %w", err)
	}
	return nil
}

func (w *Worker) stop(ctx context.Context, s step, state, code string) error {
	return w.stopTx(ctx, w.pool, s, state, code)
}

func (w *Worker) stopTx(ctx context.Context, q postgres.Querier, s step, state, code string) error {
	_, err := q.Exec(ctx, `
		UPDATE generation.steps SET state = $3, last_error_code = $4, lease_owner = NULL, lease_until = NULL, updated_at = $5
		WHERE id = $1 AND state = 'running' AND lease_owner = $2`, s.id, w.cfg.Owner, state, code, w.now())
	if err != nil {
		return fmt.Errorf("generation: stop step: %w", err)
	}
	w.log.Warn("generation step stopped", slog.String("order_id", s.orderID), slog.String("kind", s.kind),
		slog.String("state", state), slog.String("code", code))
	return nil
}

func (w *Worker) retryLater(ctx context.Context, s step, code string) error {
	now := w.now()
	_, err := w.pool.Exec(ctx, `
		UPDATE generation.steps SET state = 'queued', run_after = $3, last_error_code = $4,
		       lease_owner = NULL, lease_until = NULL, updated_at = $5
		WHERE id = $1 AND state = 'running' AND lease_owner = $2`, s.id, w.cfg.Owner, now.Add(w.cfg.RetryPause), code, now)
	if err != nil {
		return fmt.Errorf("generation: retry later: %w", err)
	}
	return nil
}

func (w *Worker) hasResult(ctx context.Context, s step) (bool, error) {
	table := "generation.readings"
	if s.kind == KindIllustration {
		table = "generation.illustrations"
	}
	var ok bool
	if err := w.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE order_id = $1)`, s.orderID).Scan(&ok); err != nil {
		return false, fmt.Errorf("generation: accepted result: %w", err)
	}
	return ok, nil
}

// Recover handles running steps whose lease expired (§13.3): a started call
// without a saved answer may have been paid → needs_review; a saved answer
// or no call at all → back to the queue (the saved answer is re-validated
// without a new call).
func (w *Worker) Recover(ctx context.Context) (int, error) {
	now := w.now()
	n := 0
	err := postgres.WithTx(ctx, w.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT st.id,
			       (SELECT c.id::text FROM generation.provider_calls c
			        WHERE c.step_id = st.id AND c.state = 'started' AND c.raw_sha256 IS NULL LIMIT 1)
			FROM generation.steps st
			WHERE st.state = 'running' AND st.lease_until < $1
			FOR UPDATE OF st SKIP LOCKED`, now)
		if err != nil {
			return err
		}
		type expired struct {
			stepID string
			callID *string
		}
		var list []expired
		for rows.Next() {
			var e expired
			if err := rows.Scan(&e.stepID, &e.callID); err != nil {
				rows.Close()
				return err
			}
			list = append(list, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, e := range list {
			state, code := StateQueued, ""
			if e.callID != nil {
				state, code = StateNeedsReview, errInterrupted
				if _, err := tx.Exec(ctx, `
					UPDATE generation.provider_calls SET state = 'uncertain', error_code = $2, finished_at = $3
					WHERE id = $1`, *e.callID, errInterrupted, now); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE generation.steps SET state = $2, last_error_code = NULLIF($3, ''), lease_owner = NULL,
				       lease_until = NULL, run_after = $4, updated_at = $4
				WHERE id = $1`, e.stepID, state, code, now); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("generation: recover: %w", err)
	}
	return n, nil
}
