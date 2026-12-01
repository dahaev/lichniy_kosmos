package httpapi

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const codeRateLimited = "rate_limited"

// Limiter is a per-key event counter; platform/ratelimit.Limiter satisfies it.
type Limiter interface {
	Allow(key string) (bool, time.Duration)
}

// clientIP is the rate-limit key. Behind the production Caddy the peer is
// the proxy, and Caddy replaces X-Forwarded-For with the client address, so
// the last entry is trusted only when the deployment says so.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limited answers 429 with Retry-After once the client exceeds l; a nil
// limiter disables the limit.
func limited(l Limiter, trustProxy bool, detail string, next http.HandlerFunc) http.HandlerFunc {
	if l == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, retry := l.Allow(clientIP(r, trustProxy)); !ok {
			w.Header().Set("Retry-After", retryAfterSeconds(retry))
			writeProblem(w, r, http.StatusTooManyRequests, codeRateLimited, detail)
			return
		}
		next(w, r)
	}
}

// retryAfterSeconds renders Retry-After: whole seconds, at least 1.
func retryAfterSeconds(d time.Duration) string {
	return strconv.Itoa(max(1, int(math.Ceil(d.Seconds()))))
}
