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

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, http.StatusNotFound, codeNotFound, "Ресурс не найден.")
	})

	return chain(mux,
		withRequestID,
		withAccessLog(opts.Logger),
		withRecover(opts.Logger),
		withSecurityHeaders,
		withBodyLimit,
	)
}
