// Package httpapi is the HTTP transport: routing, middleware, DTOs and
// problem+json errors over module services. Business rules live in modules.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// Options configures the HTTP handler.
type Options struct {
	Logger       *slog.Logger
	Checks       []Check
	ReadyTimeout time.Duration
	Public       PublicConfig

	// Places and Profiles serve the intake endpoints; nil leaves them unrouted.
	Places   PlaceDirectory
	Profiles ProfileChecker
	// PlaceLimit and ProfileLimit cap public calls per client; nil disables.
	PlaceLimit   Limiter
	ProfileLimit Limiter
	// TrustProxy takes the client address from X-Forwarded-For (production Caddy).
	TrustProxy bool

	// Sessions and Access serve the session and code login (slice 5); nil
	// leaves them unrouted. Orders and Results serve orders (slice 6).
	Sessions SessionStore
	Access   AccessService
	// CodeLogin routes POST /auth/code (features.code_login).
	CodeLogin bool
	Orders    OrderCreator
	Results   OrderViewer
	Cookie    CookieConfig
	// CodeLimit counts code login attempts in PostgreSQL; nil disables.
	CodeLimit AttemptLimiter
	// OrderCreateLimit and OrderReadLimit cap order calls per client.
	OrderCreateLimit Limiter
	OrderReadLimit   Limiter
	// AllowedOrigins is the CSRF allow list for state-changing calls (§9.4).
	AllowedOrigins []string
}

// NewHandler returns the root handler for health probes and /api/v1.
func NewHandler(opts Options) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(opts.Logger, opts.Checks, opts.ReadyTimeout))
	mux.HandleFunc("GET /api/v1/config", handleConfig(opts.Public))

	if opts.Places != nil {
		mux.HandleFunc("GET /api/v1/places", limited(opts.PlaceLimit, opts.TrustProxy,
			"Слишком много запросов подряд. Подожди минуту и попробуй снова.",
			handleSearchPlaces(opts.Places, opts.Logger)))
		mux.HandleFunc("GET /api/v1/places/{id}", limited(opts.PlaceLimit, opts.TrustProxy,
			"Слишком много запросов подряд. Подожди минуту и попробуй снова.",
			handleGetPlace(opts.Places, opts.Logger)))
	}
	if opts.Profiles != nil {
		mux.HandleFunc("POST /api/v1/profile-checks", limited(opts.ProfileLimit, opts.TrustProxy,
			"Слишком много проверок подряд. Подожди минуту и попробуй снова.",
			handleProfileCheck(opts.Profiles, opts.Logger)))
	}

	if opts.Sessions != nil && opts.Access != nil {
		s := &sessions{store: opts.Sessions, access: opts.Access, cookie: opts.Cookie, log: opts.Logger}
		mux.HandleFunc("GET /api/v1/session", s.handleGet)
		if opts.CodeLogin {
			mux.HandleFunc("POST /api/v1/auth/code", s.handleCodeLogin(opts.CodeLimit, opts.TrustProxy))
		}
		if opts.Orders != nil {
			mux.HandleFunc("POST /api/v1/orders", limited(opts.OrderCreateLimit, opts.TrustProxy,
				"Слишком много попыток. Подожди немного и попробуй снова.", handleCreateOrder(s, opts.Orders)))
		}
		if opts.Results != nil {
			mux.HandleFunc("GET /api/v1/orders/{id}", sessionKeyed(opts.OrderReadLimit, opts.Cookie, opts.TrustProxy,
				handleGetOrder(s, opts.Results)))
			mux.HandleFunc("GET /api/v1/orders/{id}/reading", sessionKeyed(opts.OrderReadLimit, opts.Cookie, opts.TrustProxy,
				handleGetReading(s, opts.Results)))
			mux.HandleFunc("GET /api/v1/orders/{id}/files/{kind}", sessionKeyed(opts.OrderReadLimit, opts.Cookie, opts.TrustProxy,
				handleGetFile(s, opts.Results)))
		}
	}

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, http.StatusNotFound, codeNotFound, "Ресурс не найден.")
	})

	return chain(mux,
		withRequestID,
		withAccessLog(opts.Logger),
		withRecover(opts.Logger),
		withSecurityHeaders,
		withBodyLimit,
		withOrigin(opts.AllowedOrigins),
	)
}
