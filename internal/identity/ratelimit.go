package identity

import (
	"context"
	"sync"
	"time"
)

// RateLimitStore persists sliding-window failure timestamps per key so sign-in and bearer limits
// can be shared across multiple processes or Lambda instances (ADR 0051).
// Implementations must be safe for concurrent use.
type RateLimitStore interface {
	Blocked(ctx context.Context, keys ...string) (time.Duration, bool, error)
	RecordFailure(ctx context.Context, keys ...string) error
	Clear(ctx context.Context, key string) error
}

// Limiter counts failed sign-ins in a sliding window per key (ADR 0012).
// A key is blocked once it holds max failures inside the window. Callers pass both the
// client address and the login, so either one can lock the other out.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	max     int
	window  time.Duration
	now     func() time.Time
}

// NewLimiter returns a limiter that allows max failures per key in each window.
func NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{buckets: map[string][]time.Time{}, max: max, window: window, now: now}
}

// Blocked reports whether any key is full, and how long until the oldest failure expires.
func (l *Limiter) Blocked(keys ...string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var retry time.Duration
	for _, k := range keys {
		entries := l.prune(k, now)
		if len(entries) < l.max {
			continue
		}
		if wait := l.window - now.Sub(entries[0]); wait > retry {
			retry = wait
		}
	}
	if retry <= 0 {
		return 0, false
	}
	return retry, true
}

// RecordFailure counts one failed sign-in against each key.
func (l *Limiter) RecordFailure(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, k := range keys {
		l.buckets[k] = append(l.prune(k, now), now)
	}
}

// Clear forgets the failures of one key. A successful sign-in clears its login only.
func (l *Limiter) Clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
}

// prune drops failures that left the window. The caller holds the lock.
func (l *Limiter) prune(key string, now time.Time) []time.Time {
	entries := l.buckets[key]
	kept := entries[:0]
	for _, ts := range entries {
		if now.Sub(ts) < l.window {
			kept = append(kept, ts)
		}
	}
	l.buckets[key] = kept
	return kept
}

// Store returns the limiter as a RateLimitStore, for a single process. It never fails.
func (l *Limiter) Store() RateLimitStore { return memoryLimits{l} }

type memoryLimits struct{ l *Limiter }

func (m memoryLimits) Blocked(_ context.Context, keys ...string) (time.Duration, bool, error) {
	retry, blocked := m.l.Blocked(keys...)
	return retry, blocked, nil
}

func (m memoryLimits) RecordFailure(_ context.Context, keys ...string) error {
	m.l.RecordFailure(keys...)
	return nil
}

func (m memoryLimits) Clear(_ context.Context, key string) error {
	m.l.Clear(key)
	return nil
}
