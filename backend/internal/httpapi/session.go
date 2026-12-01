package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/identity"
)

// Error codes of sessions and code login (§15.3).
const (
	codeUnauthenticated     = "unauthenticated"
	codeCodeMalformed       = "code_malformed"
	codeCodeInvalid         = "code_invalid"
	codeCodeBoundToAccount  = "code_bound_to_account"
	codeSessionConflict     = "session_conflict"
	detailUnauthenticated   = "Сессия закончилась. Введи код ещё раз."
	detailCodeMalformed     = "Код не распознан. Проверь, что он введён полностью. Если код получен до запуска нового сайта, напиши в поддержку."
	detailCodeInvalid       = "Этот код не подходит. Проверь, что он введён полностью, или напиши в поддержку."
	detailBoundToAccount    = "Этот код уже привязан к личному кабинету, поэтому его нельзя ввести здесь."
	detailSessionConflict   = "В этом браузере уже открыт другой код. Подтверди замену, чтобы продолжить с новым."
	detailCodeRateLimited   = "Слишком много попыток. Подожди минуту и попробуй снова."
	detailRequestUnreadable = "Запрос не разобран."
)

// SessionStore is the server-side session store; identity.Sessions satisfies it.
type SessionStore interface {
	StartCode(ctx context.Context, entitlementID, replaceID string) (identity.Session, string, error)
	Resolve(ctx context.Context, token string) (identity.Session, error)
}

// AccessService is code login and entitlement reads; access.Service satisfies it.
type AccessService interface {
	Login(ctx context.Context, raw string) (access.Entitlement, error)
	Get(ctx context.Context, id string) (access.Entitlement, error)
}

// AttemptLimiter counts attempts that must survive restarts (code login,
// §10.3); platform/ratelimit.Store satisfies it.
type AttemptLimiter interface {
	Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// CookieConfig names the session cookie. Production: `__Host-lk_sid`,
// Secure. Local http development may turn Secure off; the name then drops
// the `__Host-` prefix, which browsers reject without Secure.
type CookieConfig struct {
	Secure bool
}

func (c CookieConfig) name() string {
	if c.Secure {
		return "__Host-lk_sid"
	}
	return "lk_sid"
}

func (c CookieConfig) set(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is false only for local http (config refuses it in staging/production)
		Name: c.name(), Value: token, Path: "/", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteLaxMode,
	})
}

// principal is a live code session and its entitlement. The entitlement
// may be blocked: reading an existing order stays allowed (§9.2).
type principal struct {
	session     identity.Session
	entitlement access.Entitlement
}

type sessions struct {
	store  SessionStore
	access AccessService
	cookie CookieConfig
	log    *slog.Logger
}

// resolve returns the principal of the request; ok is false when there is
// no live session or the entitlement moved to an account (§9.2).
func (s *sessions) resolve(r *http.Request) (principal, bool, error) {
	c, err := r.Cookie(s.cookie.name())
	if err != nil {
		return principal{}, false, nil
	}
	sess, err := s.store.Resolve(r.Context(), c.Value)
	if errors.Is(err, identity.ErrNoSession) {
		return principal{}, false, nil
	}
	if err != nil {
		return principal{}, false, err
	}
	ent, err := s.access.Get(r.Context(), sess.EntitlementID)
	if errors.Is(err, access.ErrNotFound) {
		return principal{}, false, nil
	}
	if err != nil {
		return principal{}, false, err
	}
	if ent.Bound {
		return principal{}, false, nil
	}
	return principal{session: sess, entitlement: ent}, true, nil
}

type entitlementDTO struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	CodeMask string `json:"code_mask"`
	OrderID  string `json:"order_id,omitempty"`
}

type sessionDTO struct {
	Principal   string          `json:"principal"`
	ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
	Entitlement *entitlementDTO `json:"entitlement,omitempty"`
}

func codeSessionDTO(p principal) sessionDTO {
	expires := p.session.ExpiresAt.UTC().Truncate(time.Second)
	e := &entitlementDTO{ID: p.entitlement.ID, State: p.entitlement.State, CodeMask: p.entitlement.Mask}
	if p.entitlement.State == access.StateConsumed {
		e.OrderID = p.entitlement.OrderID
	}
	return sessionDTO{Principal: "code", ExpiresAt: &expires, Entitlement: e}
}

func (s *sessions) handleGet(w http.ResponseWriter, r *http.Request) {
	p, ok, err := s.resolve(r)
	if err != nil {
		internalError(w, r, s.log, "session resolve failed", err)
		return
	}
	// A blocked code ends the session for the client (contract getSession).
	if !ok || !p.entitlement.Usable() {
		writeJSON(w, http.StatusOK, sessionDTO{Principal: "anonymous"})
		return
	}
	writeJSON(w, http.StatusOK, codeSessionDTO(p))
}

type codeLoginRequest struct {
	Code           *string `json:"code"`
	ReplaceSession *bool   `json:"replace_session"`
}

// Code login attempt limits (§10.3, §18): per client address and globally.
const (
	codeAttemptsPerIP     = 20
	codeAttemptsGlobal    = 2000
	codeAttemptsWindow    = 10 * time.Minute
	codeLoginMaxCodeRunes = 64
)

func (s *sessions) handleCodeLogin(limiter AttemptLimiter, trustProxy bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if limiter != nil {
			for _, l := range []struct {
				key   string
				limit int
			}{{"code-login:ip:" + clientIP(r, trustProxy), codeAttemptsPerIP}, {"code-login:global", codeAttemptsGlobal}} {
				ok, retry, err := limiter.Hit(r.Context(), l.key, l.limit, codeAttemptsWindow)
				if err != nil {
					internalError(w, r, s.log, "code login limiter failed", err)
					return
				}
				if !ok {
					w.Header().Set("Retry-After", retryAfterSeconds(retry))
					writeProblem(w, r, http.StatusTooManyRequests, codeRateLimited, detailCodeRateLimited)
					return
				}
			}
		}

		data, err := io.ReadAll(r.Body)
		var req codeLoginRequest
		if err != nil || decodeStrict(data, &req) != nil || req.Code == nil ||
			*req.Code == "" || len([]rune(*req.Code)) > codeLoginMaxCodeRunes {
			writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, detailRequestUnreadable)
			return
		}

		ent, err := s.access.Login(r.Context(), *req.Code)
		switch {
		case errors.Is(err, access.ErrMalformed):
			writeProblem(w, r, http.StatusUnprocessableEntity, codeCodeMalformed, detailCodeMalformed)
			return
		case errors.Is(err, access.ErrInvalid):
			writeProblem(w, r, http.StatusUnprocessableEntity, codeCodeInvalid, detailCodeInvalid)
			return
		case errors.Is(err, access.ErrBoundToAccount):
			writeProblem(w, r, http.StatusForbidden, codeCodeBoundToAccount, detailBoundToAccount)
			return
		case err != nil:
			internalError(w, r, s.log, "code login failed", err)
			return
		}

		current, live, err := s.resolve(r)
		if err != nil {
			internalError(w, r, s.log, "session resolve failed", err)
			return
		}
		live = live && current.entitlement.Usable()
		if live && current.session.EntitlementID == ent.ID {
			writeJSON(w, http.StatusOK, codeSessionDTO(principal{session: current.session, entitlement: ent}))
			return
		}
		if live && (req.ReplaceSession == nil || !*req.ReplaceSession) {
			writeProblem(w, r, http.StatusConflict, codeSessionConflict, detailSessionConflict)
			return
		}
		replace := ""
		if live {
			replace = current.session.ID
		}
		sess, token, err := s.store.StartCode(r.Context(), ent.ID, replace)
		if err != nil {
			internalError(w, r, s.log, "session start failed", err)
			return
		}
		s.cookie.set(w, token, sess.ExpiresAt)
		writeJSON(w, http.StatusOK, codeSessionDTO(principal{session: sess, entitlement: ent}))
	}
}

// withOrigin is the CSRF guard of §9.4 for state-changing API calls: a
// browser Origin must be one of the configured origins, and the body must be
// JSON. An empty allow list turns the Origin check off (unit tests only;
// configuration requires it outside local and test).
func withOrigin(allowed []string) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions ||
				!strings.HasPrefix(r.URL.Path, "/api/") {
				next.ServeHTTP(w, r)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && len(allowed) > 0 && !slices.Contains(allowed, o) {
				writeProblem(w, r, http.StatusForbidden, codeValidationFailed, "Запрос отклонён.")
				return
			}
			if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
				writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, detailRequestUnreadable)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
