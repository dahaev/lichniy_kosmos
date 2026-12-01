// Package audit records owner and system actions without secrets or personal data.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Event is one audit record. Data must hold identifiers only: no names,
// birth data, emails or codes (ARCH §7.4).
type Event struct {
	Actor       string // "owner:cli", "code_session", "system"
	Action      string // "codes.batch_create", "order.create", …
	SubjectType string
	SubjectID   string
	Data        map[string]any
}

// Record writes e through q, usually inside the caller's transaction.
func Record(ctx context.Context, q postgres.Querier, e Event) error {
	data := []byte("{}")
	if len(e.Data) > 0 {
		var err error
		if data, err = json.Marshal(e.Data); err != nil {
			return fmt.Errorf("audit: encode %s: %w", e.Action, err)
		}
	}
	_, err := q.Exec(ctx,
		`INSERT INTO audit.events (id, actor, action, subject_type, subject_id, data) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.NewV7().String(), e.Actor, e.Action, e.SubjectType, e.SubjectID, data)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	return nil
}
