package access

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/audit"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Product is the only product of the MVP: a natal chart reading.
const Product = "natal_reading"

// Entitlement states (ARCH §6.4).
const (
	StateAvailable = "available"
	StateConsumed  = "consumed"
	StateBlocked   = "blocked"
)

// Errors of code login and order spending. ErrInvalid is the single answer
// for unknown, not issued, blocked and foreign-product codes (§10.3).
var (
	ErrInvalid        = errors.New("access: code is not valid")
	ErrBoundToAccount = errors.New("access: entitlement is bound to an account")
	ErrNotFound       = errors.New("access: entitlement not found")
	ErrBlocked        = errors.New("access: entitlement is blocked")
	ErrConsumed       = errors.New("access: entitlement is already consumed")
)

// Entitlement is one right to one order (§6.3).
type Entitlement struct {
	ID    string
	State string
	// Mask is the public tail of the code (contract CodeMask).
	Mask string
	// Bound is true once the entitlement belongs to an account (slice 7).
	Bound bool
	// OrderID is set when State is consumed.
	OrderID string
	// CodeBlocked: the owner blocked the code. New spending stops; reading an
	// existing order does not (§9.2, §10.5).
	CodeBlocked bool
}

// Usable reports whether a code session may act on the entitlement:
// not bound to an account and not blocked (§9.2).
func (e Entitlement) Usable() bool {
	return !e.Bound && !e.CodeBlocked && e.State != StateBlocked
}

// Service is the access module over PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
	keys Keys
	now  func() time.Time
}

// NewService returns the access service.
func NewService(pool *pgxpool.Pool, keys Keys, now func() time.Time) *Service {
	return &Service{pool: pool, keys: keys, now: now}
}

const entitlementColumns = `e.id, e.state, c.mask, e.account_id IS NOT NULL, COALESCE(e.consumed_order_id::text, ''), c.state = 'blocked'`

func scanEntitlement(row pgx.Row) (Entitlement, error) {
	var e Entitlement
	err := row.Scan(&e.ID, &e.State, &e.Mask, &e.Bound, &e.OrderID, &e.CodeBlocked)
	return e, err
}

// Login is the code login (§10.3): it finds the issued code, creates its
// entitlement on first presentation and returns it. It never spends.
func (s *Service) Login(ctx context.Context, raw string) (Entitlement, error) {
	body, err := Normalize(raw)
	if err != nil {
		return Entitlement{}, err
	}
	var ent Entitlement
	err = postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var codeID, codeState, product string
		err := tx.QueryRow(ctx, `
			SELECT c.id, c.state, b.product
			FROM access.codes c JOIN access.code_batches b ON b.id = c.batch_id
			WHERE c.lookup_hmac = $1
			FOR UPDATE OF c`, s.keys.lookup(body)).Scan(&codeID, &codeState, &product)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return fmt.Errorf("access: find code: %w", err)
		}
		if codeState != "issued" || product != Product {
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO access.entitlements (id, product, source, code_id, state, created_at)
			VALUES ($1, $2, 'code', $3, 'available', $4)
			ON CONFLICT (code_id) DO NOTHING`,
			uuid.NewV7().String(), product, codeID, s.now()); err != nil {
			return fmt.Errorf("access: create entitlement: %w", err)
		}
		ent, err = scanEntitlement(tx.QueryRow(ctx, `
			SELECT `+entitlementColumns+`
			FROM access.entitlements e JOIN access.codes c ON c.id = e.code_id
			WHERE e.code_id = $1`, codeID))
		if err != nil {
			return fmt.Errorf("access: read entitlement: %w", err)
		}
		return nil
	})
	if err != nil {
		return Entitlement{}, err
	}
	switch {
	case ent.State == StateBlocked:
		return Entitlement{}, ErrInvalid
	case ent.Bound:
		return Entitlement{}, ErrBoundToAccount
	}
	return ent, nil
}

// Get returns an entitlement by id.
func (s *Service) Get(ctx context.Context, id string) (Entitlement, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Entitlement{}, ErrNotFound
	}
	ent, err := scanEntitlement(s.pool.QueryRow(ctx, `
		SELECT `+entitlementColumns+`
		FROM access.entitlements e JOIN access.codes c ON c.id = e.code_id
		WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entitlement{}, ErrNotFound
	}
	if err != nil {
		return Entitlement{}, fmt.Errorf("access: get entitlement: %w", err)
	}
	return ent, nil
}

// LockForOrder locks the code (shared) and the entitlement (exclusive) in
// the lock order of §7.3 inside the order transaction and returns the
// entitlement as it is now.
func LockForOrder(ctx context.Context, tx postgres.Querier, entitlementID string) (Entitlement, error) {
	var codeID string
	err := tx.QueryRow(ctx, `
		SELECT c.id FROM access.codes c JOIN access.entitlements e ON e.code_id = c.id
		WHERE e.id = $1
		FOR SHARE OF c`, entitlementID).Scan(&codeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entitlement{}, ErrNotFound
	}
	if err != nil {
		return Entitlement{}, fmt.Errorf("access: lock code: %w", err)
	}
	ent, err := scanEntitlement(tx.QueryRow(ctx, `
		SELECT `+entitlementColumns+`
		FROM access.entitlements e JOIN access.codes c ON c.id = e.code_id
		WHERE e.id = $1
		FOR UPDATE OF e`, entitlementID))
	if err != nil {
		return Entitlement{}, fmt.Errorf("access: lock entitlement: %w", err)
	}
	return ent, nil
}

// Consume spends a locked available entitlement on orderID (§11.2). The
// entitlement keeps the order id; access never reads orders.
func Consume(ctx context.Context, tx postgres.Querier, entitlementID, orderID string, at time.Time) error {
	tag, err := tx.Exec(ctx, `
		UPDATE access.entitlements
		SET state = 'consumed', consumed_order_id = $2, consumed_at = $3
		WHERE id = $1 AND state = 'available'`, entitlementID, orderID, at)
	if err != nil {
		return fmt.Errorf("access: consume: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrConsumed
	}
	return audit.Record(ctx, tx, audit.Event{Actor: "code_session", Action: "entitlement.consume",
		SubjectType: "entitlement", SubjectID: entitlementID, Data: map[string]any{"order_id": orderID}})
}
