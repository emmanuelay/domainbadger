package app

import (
	"context"
	"sync"
	"time"
)

// limiter spaces out requests to the same host, across all workers
type limiter struct {
	delay time.Duration
	mu    sync.Mutex
	next  map[string]time.Time
}

func newLimiter(delay time.Duration) *limiter {
	return &limiter{delay: delay, next: map[string]time.Time{}}
}

// wait blocks until the host may be contacted, or the context is cancelled
func (l *limiter) wait(ctx context.Context, host string) error {
	l.mu.Lock()
	now := time.Now()
	slot := l.next[host]
	if slot.Before(now) {
		slot = now
	}
	l.next[host] = slot.Add(l.delay)
	l.mu.Unlock()

	timer := time.NewTimer(slot.Sub(now))
	defer timer.Stop()

	select {
	case <-timer.C:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
