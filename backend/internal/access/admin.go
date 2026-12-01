package access

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/dahaev/lichniy_kosmos/backend/internal/audit"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Owner operations (§10.3, §10.6), run only from the CLI on the server.

// MaxBatchSize is the largest batch the owner may create at once.
const MaxBatchSize = 500

const ownerActor = "owner:cli"

// Batch is a code batch.
type Batch struct {
	ID    string
	Label string
	Size  int
	State string
}

// IssuedCode is one code of an export: the full code goes only to a file or
// the terminal on the server, never to logs or audit.
type IssuedCode struct {
	Code  string // LK-XXXXX-…
	Mask  string
	State string
}

// ErrBatchNotFound means no batch has the given id.
var ErrBatchNotFound = errors.New("access: batch not found")

// CreateBatch creates size prepared codes. It is idempotent by key: a
// repeated call returns the existing batch and created=false.
func (s *Service) CreateBatch(ctx context.Context, label string, size int, key string) (Batch, bool, error) {
	if size < 1 || size > MaxBatchSize {
		return Batch{}, false, fmt.Errorf("access: batch size %d is outside 1…%d", size, MaxBatchSize)
	}
	if label == "" || key == "" {
		return Batch{}, false, errors.New("access: batch label and idempotency key are required")
	}
	batch := Batch{ID: uuid.NewV7().String(), Label: label, Size: size, State: "prepared"}
	created := true
	err := postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO access.code_batches (id, label, product, size, state, idempotency_key, created_by, created_at)
			VALUES ($1, $2, $3, $4, 'prepared', $5, $6, $7)
			ON CONFLICT (idempotency_key) DO NOTHING`,
			batch.ID, label, Product, size, key, ownerActor, s.now())
		if err != nil {
			return fmt.Errorf("access: create batch: %w", err)
		}
		if tag.RowsAffected() == 0 {
			created = false
			return tx.QueryRow(ctx, `SELECT id, label, size, state FROM access.code_batches WHERE idempotency_key = $1`, key).
				Scan(&batch.ID, &batch.Label, &batch.Size, &batch.State)
		}
		version := s.keys.version()
		for range size {
			body := generateBody()
			codeID := uuid.NewV7().String()
			ciphertext, nonce, err := s.keys.seal(body, codeID, batch.ID, Product)
			if err != nil {
				return fmt.Errorf("access: seal code: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO access.codes (id, batch_id, lookup_hmac, ciphertext, nonce, mask, state, key_version)
				VALUES ($1, $2, $3, $4, $5, $6, 'prepared', $7)`,
				codeID, batch.ID, s.keys.lookup(body), ciphertext, nonce, Mask(body), version); err != nil {
				return fmt.Errorf("access: insert code: %w", err)
			}
		}
		return audit.Record(ctx, tx, audit.Event{Actor: ownerActor, Action: "codes.batch_create",
			SubjectType: "code_batch", SubjectID: batch.ID, Data: map[string]any{"size": size}})
	})
	if err != nil {
		return Batch{}, false, err
	}
	return batch, created, nil
}

// IssueBatch moves a prepared batch and its prepared codes to issued.
// Issuing an issued batch again changes nothing.
func (s *Service) IssueBatch(ctx context.Context, batchID string) error {
	if _, err := uuid.Parse(batchID); err != nil {
		return ErrBatchNotFound
	}
	return postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var state string
		err := tx.QueryRow(ctx, `SELECT state FROM access.code_batches WHERE id = $1 FOR UPDATE`, batchID).Scan(&state)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBatchNotFound
		}
		if err != nil {
			return fmt.Errorf("access: lock batch: %w", err)
		}
		if state == "issued" {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE access.codes SET state = 'issued' WHERE batch_id = $1 AND state = 'prepared'`, batchID); err != nil {
			return fmt.Errorf("access: issue codes: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE access.code_batches SET state = 'issued', issued_at = $2 WHERE id = $1`, batchID, s.now()); err != nil {
			return fmt.Errorf("access: issue batch: %w", err)
		}
		return audit.Record(ctx, tx, audit.Event{Actor: ownerActor, Action: "codes.batch_issue",
			SubjectType: "code_batch", SubjectID: batchID})
	})
}

// ExportBatch decrypts the codes of a batch for the owner (audited).
func (s *Service) ExportBatch(ctx context.Context, batchID string) ([]IssuedCode, error) {
	if _, err := uuid.Parse(batchID); err != nil {
		return nil, ErrBatchNotFound
	}
	var out []IssuedCode
	err := postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var product string
		err := tx.QueryRow(ctx, `SELECT product FROM access.code_batches WHERE id = $1`, batchID).Scan(&product)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBatchNotFound
		}
		if err != nil {
			return fmt.Errorf("access: read batch: %w", err)
		}
		rows, err := tx.Query(ctx, `SELECT id, ciphertext, nonce, mask, state FROM access.codes WHERE batch_id = $1 ORDER BY id`, batchID)
		if err != nil {
			return fmt.Errorf("access: read codes: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, mask, state string
			var ciphertext, nonce []byte
			if err := rows.Scan(&id, &ciphertext, &nonce, &mask, &state); err != nil {
				return err
			}
			body, err := s.keys.open(ciphertext, nonce, id, batchID, product)
			if err != nil {
				return err
			}
			out = append(out, IssuedCode{Code: Format(body), Mask: mask, State: state})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{Actor: ownerActor, Action: "codes.export",
			SubjectType: "code_batch", SubjectID: batchID, Data: map[string]any{"count": len(out)}})
	})
	return out, err
}

// Block blocks one code (§10.3): the code becomes blocked and its available
// entitlement blocked. A consumed entitlement keeps its order readable.
func (s *Service) Block(ctx context.Context, raw, reason string) error {
	body, err := Normalize(raw)
	if err != nil {
		return err
	}
	if reason == "" {
		return errors.New("access: a block reason is required")
	}
	return postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var codeID string
		err := tx.QueryRow(ctx, `SELECT id FROM access.codes WHERE lookup_hmac = $1 FOR UPDATE`, s.keys.lookup(body)).Scan(&codeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return fmt.Errorf("access: find code: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE access.codes SET state = 'blocked', blocked_reason = $2 WHERE id = $1`, codeID, reason); err != nil {
			return fmt.Errorf("access: block code: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE access.entitlements SET state = 'blocked' WHERE code_id = $1 AND state = 'available'`, codeID); err != nil {
			return fmt.Errorf("access: block entitlement: %w", err)
		}
		return audit.Record(ctx, tx, audit.Event{Actor: ownerActor, Action: "codes.block",
			SubjectType: "code", SubjectID: codeID})
	})
}
