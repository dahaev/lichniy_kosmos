package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterWindow(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	l := New(2, time.Minute, func() time.Time { return now })

	for i := range 2 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("event %d refused", i)
		}
	}
	now = now.Add(20 * time.Second)
	ok, retry := l.Allow("a")
	if ok || retry != 40*time.Second {
		t.Fatalf("third event = %v, %v; want refused, retry 40s", ok, retry)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("other keys are independent")
	}

	now = now.Add(40 * time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("new window must allow again")
	}
}

func TestLimiterRetryAtLeastOneSecond(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	l := New(1, time.Minute, func() time.Time { return now })
	l.Allow("a")
	now = now.Add(time.Minute - time.Millisecond)
	if _, retry := l.Allow("a"); retry != time.Second {
		t.Errorf("retry = %v, want 1s", retry)
	}
}
