package ratelimit

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is a fixed-window counter in ops.rate_counters that survives
// restarts: code login attempts (ARCH §7.2 ops, §10.3) and, in slice 7, OTP.
// Keys are stored as SHA-256, never as client addresses.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewStore returns the PostgreSQL counter.
func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	return &Store{pool: pool, now: now}
}

// Hit counts one event for key in the current window. Over the limit it
// returns false and the time until the window ends (at least one second).
func (s *Store) Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	now := s.now()
	start := now.Truncate(window)
	sum := sha256.Sum256([]byte(key))
	var count int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO ops.rate_counters (key, window_start, count) VALUES ($1, $2, 1)
		ON CONFLICT (key, window_start) DO UPDATE SET count = ops.rate_counters.count + 1
		RETURNING count`, sum[:], start).Scan(&count)
	if err != nil {
		return false, 0, fmt.Errorf("ratelimit: hit: %w", err)
	}
	if count > limit {
		return false, max(time.Second, start.Add(window).Sub(now)), nil
	}
	return true, 0, nil
}
