// Package orders owns atomic, idempotent order creation and the immutable
// order snapshot (ARCH §11).
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
	"github.com/dahaev/lichniy_kosmos/backend/internal/audit"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// Definite refusals: nothing is created and the entitlement stays as it was.
var (
	ErrCreationUnavailable = errors.New("orders: creation is closed (legal_ready or generation)")
	ErrNotFound            = errors.New("orders: not found")
	ErrEntitlementBlocked  = errors.New("orders: entitlement is blocked")
	ErrConsentOutdated     = errors.New("orders: consent version is outdated")
	ErrIdempotencyReused   = errors.New("orders: idempotency key reused with another request")
	ErrCalculationFailed   = errors.New("orders: chart calculation failed")
)

// UsedError: the entitlement already has another order.
type UsedError struct{ OrderID string }

func (e *UsedError) Error() string { return "orders: entitlement already used by order " + e.OrderID }

// ProfileChecker validates and resolves a profile; intake.Checker satisfies it.
type ProfileChecker interface {
	Check(ctx context.Context, p intake.Profile) (intake.Checked, error)
}

// Config is the server-side creation gate (§11.3): Open requires
// legal_ready and features.generation; ConsentVersion is the current text.
type Config struct {
	Open           bool
	ConsentVersion string
}

// Service creates and reads orders.
type Service struct {
	pool    *pgxpool.Pool
	checker ProfileChecker
	eph     natal.Ephemeris
	cfg     Config
	now     func() time.Time
	// calc bounds concurrent chart calculations (§11.2).
	calc chan struct{}
}

// calcTimeout bounds one chart calculation.
const calcTimeout = 10 * time.Second

// NewService returns the orders service.
func NewService(pool *pgxpool.Pool, checker ProfileChecker, eph natal.Ephemeris, cfg Config, now func() time.Time) *Service {
	return &Service{pool: pool, checker: checker, eph: eph, cfg: cfg, now: now, calc: make(chan struct{}, 4)}
}

// CreateRequest is POST /orders after transport checks; the caller has
// already verified that EntitlementID belongs to the session.
type CreateRequest struct {
	EntitlementID  string
	IdempotencyKey string
	ConsentVersion string
	Profile        intake.Profile
}

// Created is the outcome: New is false for a repeat of the same request.
type Created struct {
	ID  string
	New bool
}

type existing struct {
	id          string
	key         string
	fingerprint []byte
}

// Create runs §11.2: validate, fast path, chart outside the transaction,
// then one transaction that locks the entitlement, inserts the order,
// consumes the entitlement and enqueues generation.
func (s *Service) Create(ctx context.Context, req CreateRequest) (Created, error) {
	if !s.cfg.Open || s.cfg.ConsentVersion == "" {
		return Created{}, ErrCreationUnavailable
	}
	checked, err := s.checker.Check(ctx, req.Profile)
	if err != nil {
		return Created{}, err // *intake.ValidationError or infrastructure
	}
	fp, err := fingerprint(req.EntitlementID, checked.Profile, req.ConsentVersion)
	if err != nil {
		return Created{}, err
	}

	if prev, err := findByEntitlement(ctx, s.pool, req.EntitlementID); err == nil {
		return repeat(prev, req.IdempotencyKey, fp)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Created{}, err
	}

	chart, err := s.calculate(ctx, checked)
	if err != nil {
		return Created{}, err
	}
	chartJSON, err := json.Marshal(chart)
	if err != nil {
		return Created{}, fmt.Errorf("%w: %w", ErrCalculationFailed, err)
	}
	facts, err := readingFacts(chartJSON)
	if err != nil {
		return Created{}, err
	}
	profileJSON, err := json.Marshal(toSnapshot(checked.Profile))
	if err != nil {
		return Created{}, err
	}
	placeJSON, err := json.Marshal(toPlaceSnapshot(checked.Place))
	if err != nil {
		return Created{}, err
	}

	orderID := uuid.NewV7().String()
	var out Created
	err = postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		ent, err := access.LockForOrder(ctx, tx, req.EntitlementID)
		if errors.Is(err, access.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		switch {
		case ent.Bound:
			return ErrNotFound
		case ent.State == access.StateConsumed:
			prev, err := findByEntitlement(ctx, tx, req.EntitlementID)
			if err != nil {
				return fmt.Errorf("orders: consumed entitlement without order: %w", err)
			}
			out, err = repeat(prev, req.IdempotencyKey, fp)
			return err
		case ent.CodeBlocked || ent.State == access.StateBlocked:
			return ErrEntitlementBlocked
		}
		if req.ConsentVersion != s.cfg.ConsentVersion {
			return ErrConsentOutdated
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `
			INSERT INTO orders.orders (id, entitlement_id, product, idempotency_scope, idempotency_key,
				request_fingerprint, profile, place, chart, chart_version, consent_version, consent_accepted_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`,
			orderID, req.EntitlementID, access.Product, "entitlement:"+req.EntitlementID, req.IdempotencyKey,
			fp, profileJSON, placeJSON, chartJSON, chart.Version, req.ConsentVersion, now); err != nil {
			return fmt.Errorf("orders: insert: %w", err)
		}
		if err := access.Consume(ctx, tx, req.EntitlementID, orderID, now); err != nil {
			return err
		}
		if err := generation.Enqueue(ctx, tx, generation.JobInput{OrderID: orderID, Facts: facts, Enabled: true}, now); err != nil {
			return err
		}
		out = Created{ID: orderID, New: true}
		return audit.Record(ctx, tx, audit.Event{Actor: "code_session", Action: "order.create",
			SubjectType: "order", SubjectID: orderID, Data: map[string]any{"entitlement_id": req.EntitlementID, "chart_mode": string(chart.Mode)}})
	})
	if err != nil {
		return Created{}, err
	}
	return out, nil
}

// repeat answers a request for an entitlement that already has an order
// (§11.3): the same request gets the same order; the same key with another
// request is a reuse; another request is "entitlement used".
func repeat(prev existing, key string, fp []byte) (Created, error) {
	switch {
	case bytes.Equal(prev.fingerprint, fp):
		return Created{ID: prev.id}, nil
	case prev.key == key:
		return Created{}, ErrIdempotencyReused
	default:
		return Created{}, &UsedError{OrderID: prev.id}
	}
}

func findByEntitlement(ctx context.Context, q postgres.Querier, entitlementID string) (existing, error) {
	var e existing
	err := q.QueryRow(ctx, `SELECT id, idempotency_key, request_fingerprint FROM orders.orders WHERE entitlement_id = $1`,
		entitlementID).Scan(&e.id, &e.key, &e.fingerprint)
	return e, err
}

// fingerprint covers entitlement_id, the normalised profile and
// consent_version (contract CreateOrder, Р-C6); the key is not part of it.
func fingerprint(entitlementID string, p intake.Profile, consentVersion string) ([]byte, error) {
	data, err := json.Marshal(struct {
		E string          `json:"e"`
		P profileSnapshot `json:"p"`
		C string          `json:"c"`
	}{entitlementID, toSnapshot(p), consentVersion})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

// calculate builds the chart. Mode by time accuracy (Q4-a without contract
// changes, ARCH §12.5): unknown → unknown; 15/30/60 → range; 0 → known.
func (s *Service) calculate(ctx context.Context, c intake.Checked) (natal.Chart, error) {
	in, err := chartInput(c)
	if err != nil {
		return natal.Chart{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, calcTimeout)
	defer cancel()
	select {
	case s.calc <- struct{}{}:
		defer func() { <-s.calc }()
	case <-ctx.Done():
		return natal.Chart{}, fmt.Errorf("%w: %w", ErrCalculationFailed, ctx.Err())
	}
	chart, err := natal.Build(ctx, s.eph, in)
	if err != nil {
		return natal.Chart{}, fmt.Errorf("%w: %w", ErrCalculationFailed, err)
	}
	return chart, nil
}

func chartInput(c intake.Checked) (natal.Input, error) {
	loc, err := c.Place.Location()
	if err != nil {
		return natal.Input{}, fmt.Errorf("%w: zone: %w", ErrCalculationFailed, err)
	}
	in := natal.Input{Latitude: c.Place.Latitude, Longitude: c.Place.Longitude, Location: loc}
	switch {
	case c.Profile.Time.Kind == intake.KindUnknown:
		d, err := time.Parse(time.DateOnly, c.Profile.BirthDate)
		if err != nil {
			return natal.Input{}, fmt.Errorf("%w: date: %w", ErrCalculationFailed, err)
		}
		in.Mode = natal.Unknown
		in.Date = natal.Date{Year: d.Year(), Month: d.Month(), Day: d.Day()}
	case c.Profile.Time.AccuracyMinutes > 0:
		in.Mode = natal.Range
		in.Moment = c.Birth
		in.Uncertainty = time.Duration(c.Profile.Time.AccuracyMinutes) * time.Minute
	default:
		in.Mode = natal.Known
		in.Moment = c.Birth
	}
	return in, nil
}

// readingFacts is the generation snapshot: the chart without its time
// basis, so no birth moment reaches the provider (§13.5).
func readingFacts(chartJSON []byte) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(chartJSON, &m); err != nil {
		return nil, err
	}
	delete(m, "time_basis")
	return json.Marshal(m)
}

// profileSnapshot is the stored profile as the user entered it.
type profileSnapshot struct {
	Name      string       `json:"name"`
	BirthDate string       `json:"birth_date"`
	PlaceID   string       `json:"place_id"`
	Time      timeSnapshot `json:"time"`
}

type timeSnapshot struct {
	Kind            string `json:"kind"`
	Value           string `json:"value,omitempty"`
	Source          string `json:"source,omitempty"`
	AccuracyMinutes int    `json:"accuracy_minutes"`
}

func toSnapshot(p intake.Profile) profileSnapshot {
	return profileSnapshot{Name: p.Name, BirthDate: p.BirthDate, PlaceID: p.PlaceID,
		Time: timeSnapshot{Kind: p.Time.Kind, Value: p.Time.Value, Source: p.Time.Source, AccuracyMinutes: p.Time.AccuracyMinutes}}
}

// PlaceSnapshot is the stored place: label, coordinates and zone at order time.
type PlaceSnapshot struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Region    string  `json:"region,omitempty"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	TimeZone  string  `json:"timezone"`
}

func toPlaceSnapshot(p places.Place) PlaceSnapshot {
	return PlaceSnapshot{ID: p.ID, Name: p.Name, Region: p.Region, Country: p.Country,
		Latitude: p.Latitude, Longitude: p.Longitude, TimeZone: p.TimeZone}
}

// Order is a stored order as its owner reads it.
type Order struct {
	ID        string
	CreatedAt time.Time
	Name      string
	BirthDate string
	// TimeKind is known or unknown; TimeValue and AccuracyMinutes are set for known.
	TimeKind        string
	TimeValue       string
	AccuracyMinutes int
	Place           PlaceSnapshot
	Chart           json.RawMessage
}

// Get returns the order when it belongs to entitlementID (§9.5): a foreign,
// missing or malformed id is the same ErrNotFound.
func (s *Service) Get(ctx context.Context, orderID, entitlementID string) (Order, error) {
	if _, err := uuid.Parse(orderID); err != nil {
		return Order{}, ErrNotFound
	}
	var o Order
	var profileJSON, placeJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, created_at, profile, place, chart FROM orders.orders
		WHERE id = $1 AND entitlement_id = $2`, orderID, entitlementID).
		Scan(&o.ID, &o.CreatedAt, &profileJSON, &placeJSON, &o.Chart)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("orders: get: %w", err)
	}
	var p profileSnapshot
	if err := json.Unmarshal(profileJSON, &p); err != nil {
		return Order{}, fmt.Errorf("orders: profile snapshot: %w", err)
	}
	if err := json.Unmarshal(placeJSON, &o.Place); err != nil {
		return Order{}, fmt.Errorf("orders: place snapshot: %w", err)
	}
	o.Name, o.BirthDate = p.Name, p.BirthDate
	o.TimeKind, o.TimeValue, o.AccuracyMinutes = p.Time.Kind, p.Time.Value, p.Time.AccuracyMinutes
	return o, nil
}
