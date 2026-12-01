// Package identity owns server-side sessions and principal resolution;
// accounts and email OTP arrive in slice 7.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

// CodeSessionTTL is the lifetime of a code session (ARCH §9.2, Q2 proposal).
const CodeSessionTTL = 7 * 24 * time.Hour

// touchEvery limits last_seen_at writes.
const touchEvery = 5 * time.Minute

// ErrNoSession means the token names no live session: never issued,
// expired or revoked.
var ErrNoSession = errors.New("identity: no live session")

// Session is a live server-side session. Only code sessions exist until
// slice 7.
type Session struct {
	ID            string
	Kind          string // "code"
	EntitlementID string
	ExpiresAt     time.Time
	lastSeen      time.Time
}

// Sessions stores sessions in identity.sessions; only the SHA-256 of the
// token is kept.
type Sessions struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewSessions returns the session store.
func NewSessions(pool *pgxpool.Pool, now func() time.Time) *Sessions {
	return &Sessions{pool: pool, now: now}
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// StartCode issues a new code session for entitlementID and revokes the
// session being replaced (replaceID, may be empty) in the same transaction.
// It returns the session and the raw token for the cookie.
func (s *Sessions) StartCode(ctx context.Context, entitlementID, replaceID string) (Session, string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Session{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	now := s.now()
	sess := Session{ID: uuid.NewV7().String(), Kind: "code", EntitlementID: entitlementID,
		ExpiresAt: now.Add(CodeSessionTTL), lastSeen: now}
	err := postgres.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if replaceID != "" {
			if _, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, replaceID, now); err != nil {
				return fmt.Errorf("identity: revoke session: %w", err)
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO identity.sessions (id, token_hash, kind, entitlement_id, created_at, last_seen_at, expires_at)
			VALUES ($1, $2, 'code', $3, $4, $4, $5)`,
			sess.ID, hashToken(token), entitlementID, now, sess.ExpiresAt)
		if err != nil {
			return fmt.Errorf("identity: create session: %w", err)
		}
		return nil
	})
	if err != nil {
		return Session{}, "", err
	}
	return sess, token, nil
}

// Resolve returns the live session of a cookie token.
func (s *Sessions) Resolve(ctx context.Context, token string) (Session, error) {
	if token == "" || len(token) > 128 {
		return Session{}, ErrNoSession
	}
	var sess Session
	var entitlementID *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, kind, entitlement_id::text, expires_at, last_seen_at
		FROM identity.sessions
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2`,
		hashToken(token), s.now()).Scan(&sess.ID, &sess.Kind, &entitlementID, &sess.ExpiresAt, &sess.lastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("identity: resolve session: %w", err)
	}
	if entitlementID != nil {
		sess.EntitlementID = *entitlementID
	}
	if now := s.now(); now.Sub(sess.lastSeen) > touchEvery {
		// Best effort: a failed touch must not fail the request.
		_, _ = s.pool.Exec(ctx, `UPDATE identity.sessions SET last_seen_at = $2 WHERE id = $1`, sess.ID, now)
	}
	return sess, nil
}
