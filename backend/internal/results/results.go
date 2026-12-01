// Package results assembles the read-only client view of an order: the
// order snapshot plus the computed generation status (ARCH §15.4). Text and
// files join it in slices 8 and 10.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package results

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
)

// File availability (contract FileAvailability).
const (
	FileAvailable   = "available"
	FilePending     = "pending"
	FileUnavailable = "unavailable"
)

// OrderView is the contract Order.
type OrderView struct {
	Order      orders.Order
	Generation generation.Status
	// Files: txt, png, pdf availability.
	TXT, PNG, PDF string
}

// OrderReader reads an owned order; orders.Service satisfies it.
type OrderReader interface {
	Get(ctx context.Context, orderID, entitlementID string) (orders.Order, error)
}

// Service builds client views.
type Service struct {
	orders OrderReader
	pool   *pgxpool.Pool
}

// NewService returns the results service.
func NewService(o OrderReader, pool *pgxpool.Pool) *Service {
	return &Service{orders: o, pool: pool}
}

// Order returns the view of an order owned by entitlementID; orders.ErrNotFound otherwise.
func (s *Service) Order(ctx context.Context, orderID, entitlementID string) (OrderView, error) {
	o, err := s.orders.Get(ctx, orderID, entitlementID)
	if err != nil {
		return OrderView{}, err
	}
	st, err := generation.StatusOf(ctx, s.pool, o.ID)
	if err != nil {
		return OrderView{}, err
	}
	v := OrderView{Order: o, Generation: st}
	v.TXT, v.PNG, v.PDF = files(st)
	return v, nil
}

// files maps the status to file availability (contract OrderFiles). Files
// are rendered in slice 10; until then a ready order still has none.
func files(st generation.Status) (txt, png, pdf string) {
	switch {
	case st.Status == generation.StatusCalculated,
		st.Status == generation.StatusFailedRetryable,
		st.Status == generation.StatusNeedsReview && st.StopReason == "review":
		return FileUnavailable, FileUnavailable, FileUnavailable
	default:
		return FilePending, FilePending, FilePending
	}
}
