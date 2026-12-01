// Package ratelimit is an in-process fixed-window counter for public
// endpoints (ARCHITECTURE_MVP_v2 §15.2). One process serves the API, so
// memory is enough; limits that must survive restarts (OTP, code attempts)
// use ops.rate_counters in their own slices.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter allows up to Limit events per key in each window.
type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu     sync.Mutex
	start  time.Time
	counts map[string]int
}

// New returns a limiter; now is the clock (time.Now in production).
func New(limit int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{limit: limit, window: window, now: now, counts: make(map[string]int)}
}

// Allow counts one event for key. When the key is over the limit it returns
// false and how long until the window resets (at least one second).
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if now.Sub(l.start) >= l.window || now.Before(l.start) {
		// The whole map is dropped each window, so it never grows unbounded.
		l.start = now
		clear(l.counts)
	}
	if l.counts[key] >= l.limit {
		return false, max(l.start.Add(l.window).Sub(now), time.Second)
	}
	l.counts[key]++
	return true, 0
}
