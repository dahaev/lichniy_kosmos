// Package generation owns AI generation jobs and steps: the queue entry
// (Enqueue), the computed order status (§13.6), the worker with paid-call
// reservations and recovery (§13.3), the provider interface (§13.9), the
// text validator (§13.5) and the owner operations (§13.8). MockProvider
// lives in providers/mock.
//
// generation never reads orders, access or results: orders hands it an
// input snapshot inside the order transaction (§5.1a).
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package generation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// InputVersion is the format of JobInput.Facts.
const InputVersion = "facts/1"

// Step kinds and states (§13.1, §13.2).
const (
	KindReading      = "reading"
	KindIllustration = "illustration"

	StatePending         = "pending"
	StateQueued          = "queued"
	StateRunning         = "running"
	StateSucceeded       = "succeeded"
	StateFailedRetryable = "failed_retryable"
	StatePaused          = "paused"
	StateNeedsReview     = "needs_review"
)

// JobInput is the immutable snapshot the worker generates from. Facts holds
// only calculated chart indicators and uncertainty: no name, birth data,
// place, coordinates, code or ids (§13.5).
type JobInput struct {
	OrderID string
	Facts   json.RawMessage
	Enabled bool
}

// Enqueue creates the job and its steps inside the caller's order
// transaction (transactional outbox, §11.3): reading queued, illustration
// pending.
func Enqueue(ctx context.Context, tx postgres.Querier, in JobInput, at time.Time) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO generation.jobs (order_id, input, input_version, enabled, created_at)
		VALUES ($1, $2, $3, $4, $5)`, in.OrderID, in.Facts, InputVersion, in.Enabled, at); err != nil {
		return fmt.Errorf("generation: enqueue job: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO generation.steps (id, order_id, kind, state, run_after, updated_at)
		VALUES ($1, $3, 'reading', 'queued', $4, $4), ($2, $3, 'illustration', 'pending', $4, $4)`,
		uuid.NewV7().String(), uuid.NewV7().String(), in.OrderID, at); err != nil {
		return fmt.Errorf("generation: enqueue steps: %w", err)
	}
	return nil
}

// Order statuses (contract OrderStatus).
const (
	StatusCalculated      = "calculated"
	StatusQueued          = "queued"
	StatusWriting         = "writing"
	StatusIllustrating    = "illustrating"
	StatusReady           = "ready"
	StatusFailedRetryable = "failed_retryable"
	StatusNeedsReview     = "needs_review"
)

// Status is the computed state of one order's generation (§13.6).
type Status struct {
	Status            string
	ReadingReady      bool
	IllustrationReady bool
	CanResume         bool   // always false until Q14
	StopReason        string // paused | review, only for needs_review
	SupportReference  string // only for stop reason review
}

// Steps is what the status is computed from.
type Steps struct {
	Enabled      bool
	Reading      string
	Illustration string
}

// Compute maps step states to the client status. Pure; table-tested.
func Compute(orderID string, s Steps) Status {
	out := Status{
		ReadingReady:      s.Reading == StateSucceeded,
		IllustrationReady: s.Reading == StateSucceeded && s.Illustration == StateSucceeded,
	}
	switch {
	case !s.Enabled:
		out.Status = StatusCalculated
	case s.Reading == StateNeedsReview || s.Illustration == StateNeedsReview:
		out.Status, out.StopReason, out.SupportReference = StatusNeedsReview, "review", supportReference(orderID)
	case s.Reading == StatePaused || s.Illustration == StatePaused:
		out.Status, out.StopReason = StatusNeedsReview, "paused"
	case s.Reading == StateFailedRetryable || s.Illustration == StateFailedRetryable:
		out.Status = StatusFailedRetryable
	case out.IllustrationReady:
		out.Status = StatusReady
	case out.ReadingReady:
		out.Status = StatusIllustrating
	case s.Reading == StateRunning:
		out.Status = StatusWriting
	default:
		out.Status = StatusQueued
	}
	return out
}

// supportReference is the number the client quotes to support.
func supportReference(orderID string) string {
	compact := strings.ToUpper(strings.ReplaceAll(orderID, "-", ""))
	return "LK-" + compact[max(0, len(compact)-8):]
}

// StatusOf computes the status of one order.
func StatusOf(ctx context.Context, q postgres.Querier, orderID string) (Status, error) {
	var s Steps
	err := q.QueryRow(ctx, `
		SELECT j.enabled,
		       COALESCE(MAX(st.state) FILTER (WHERE st.kind = 'reading'), ''),
		       COALESCE(MAX(st.state) FILTER (WHERE st.kind = 'illustration'), '')
		FROM generation.jobs j LEFT JOIN generation.steps st ON st.order_id = j.order_id
		WHERE j.order_id = $1
		GROUP BY j.enabled`, orderID).Scan(&s.Enabled, &s.Reading, &s.Illustration)
	if err != nil {
		return Status{}, fmt.Errorf("generation: status of %s: %w", orderID, err)
	}
	return Compute(orderID, s), nil
}
