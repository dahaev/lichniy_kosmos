package generation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Owner operations (§13.8). The caller runs them in a transaction together
// with the audit record.

// ErrNothingToRequeue: the step is not stopped.
var ErrNothingToRequeue = errors.New("generation: the step is not stopped (failed_retryable, needs_review or paused)")

// ErrAckRequired: requeueing needs_review may repeat a paid call.
var ErrAckRequired = errors.New("generation: needs_review may have been paid for; pass --ack-possible-double-charge")

// StoppedStep is a row of the review list.
type StoppedStep struct {
	OrderID   string
	Kind      string
	State     string
	ErrorCode string
	Attempts  int
	UpdatedAt time.Time
}

// ReviewList lists stopped steps, oldest first.
func ReviewList(ctx context.Context, q postgres.Querier) ([]StoppedStep, error) {
	rows, err := q.Query(ctx, `
		SELECT order_id, kind, state, COALESCE(last_error_code, ''), attempts, updated_at
		FROM generation.steps
		WHERE state IN ('failed_retryable', 'needs_review', 'paused')
		ORDER BY updated_at`)
	if err != nil {
		return nil, fmt.Errorf("generation: review list: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (StoppedStep, error) {
		var s StoppedStep
		err := r.Scan(&s.OrderID, &s.Kind, &s.State, &s.ErrorCode, &s.Attempts, &s.UpdatedAt)
		return s, err
	})
}

// Requeue returns a stopped step to the queue. needs_review requires the
// owner's explicit acknowledgement of a possible double charge.
func Requeue(ctx context.Context, q postgres.Querier, orderID, kind string, ackDoubleCharge bool, at time.Time) (string, error) {
	var state string
	err := q.QueryRow(ctx, `SELECT state FROM generation.steps WHERE order_id = $1 AND kind = $2 FOR UPDATE`,
		orderID, kind).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNothingToRequeue
	}
	if err != nil {
		return "", fmt.Errorf("generation: requeue: %w", err)
	}
	switch state {
	case StateFailedRetryable, StatePaused:
	case StateNeedsReview:
		if !ackDoubleCharge {
			return "", ErrAckRequired
		}
	default:
		return "", ErrNothingToRequeue
	}
	if _, err := q.Exec(ctx, `
		UPDATE generation.steps SET state = 'queued', attempts = 0, run_after = $3, last_error_code = NULL,
		       lease_owner = NULL, lease_until = NULL, updated_at = $3
		WHERE order_id = $1 AND kind = $2`, orderID, kind, at); err != nil {
		return "", fmt.Errorf("generation: requeue: %w", err)
	}
	return state, nil
}

// ResumePaused lifts the global pause and requeues the paused steps.
func ResumePaused(ctx context.Context, q postgres.Querier, at time.Time) (int64, error) {
	if _, err := q.Exec(ctx, `UPDATE generation.queue_state SET paused = false, reason = NULL, updated_at = $1`, at); err != nil {
		return 0, fmt.Errorf("generation: resume: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE generation.steps SET state = 'queued', attempts = 0, run_after = $1, last_error_code = NULL, updated_at = $1
		WHERE state = 'paused'`, at)
	if err != nil {
		return 0, fmt.Errorf("generation: resume: %w", err)
	}
	return tag.RowsAffected(), nil
}

// AcceptedReading returns the accepted text of an order; false if none yet.
func AcceptedReading(ctx context.Context, q postgres.Querier, orderID string) (ReadingDocument, bool, error) {
	var raw []byte
	err := q.QueryRow(ctx, `SELECT content FROM generation.readings WHERE order_id = $1`, orderID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReadingDocument{}, false, nil
	}
	if err != nil {
		return ReadingDocument{}, false, fmt.Errorf("generation: reading of %s: %w", orderID, err)
	}
	var doc ReadingDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ReadingDocument{}, false, fmt.Errorf("generation: stored reading of %s: %w", orderID, err)
	}
	return doc, true, nil
}

// IllustrationBlob returns the blob of the accepted illustration; false if none yet.
func IllustrationBlob(ctx context.Context, q postgres.Querier, orderID string) (string, bool, error) {
	var sha string
	err := q.QueryRow(ctx, `SELECT blob_sha256 FROM generation.illustrations WHERE order_id = $1`, orderID).Scan(&sha)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("generation: illustration of %s: %w", orderID, err)
	}
	return sha, true, nil
}
