package app

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	initialCooldown  = 5 * time.Second
	minSlowedDelay   = time.Second
	maxDelay         = 30 * time.Second
	maxThrottleCount = 5
)

var errGaveUp = errors.New("gave up on server after repeated throttling")

// limiter spaces out requests to the same host, across all workers. A host that
// throttles us is left alone for a while, and then contacted less often.
type limiter struct {
	delay    time.Duration
	cooldown time.Duration
	mu       sync.Mutex // guards hosts and their fields
	hosts    map[string]*hostState
}

type hostState struct {
	turn        chan struct{} // held by the worker that is next in line
	delay       time.Duration
	last        time.Time // latest request
	throttledAt time.Time
	pausedUntil time.Time
	cooldown    time.Duration
	throttled   int // times throttled since the last answer
}

func newLimiter(delay time.Duration) *limiter {
	return &limiter{delay: delay, cooldown: initialCooldown, hosts: map[string]*hostState{}}
}

// host returns the state of a host. The caller must hold the lock.
func (l *limiter) host(name string) *hostState {
	h, ok := l.hosts[name]
	if !ok {
		h = &hostState{turn: make(chan struct{}, 1), delay: l.delay}
		l.hosts[name] = h
	}
	return h
}

// wait blocks until the host may be contacted, and returns the time of the
// request. It fails if the context is cancelled or if the host is given up on.
func (l *limiter) wait(ctx context.Context, name string) (time.Time, error) {
	l.mu.Lock()
	h := l.host(name)
	l.mu.Unlock()

	select {
	case h.turn <- struct{}{}:
		defer func() { <-h.turn }()
	case <-ctx.Done():
		return time.Time{}, ctx.Err()
	}

	for {
		if err := ctx.Err(); err != nil {
			return time.Time{}, err
		}

		l.mu.Lock()
		if h.throttled >= maxThrottleCount {
			l.mu.Unlock()
			return time.Time{}, errGaveUp
		}
		now := time.Now()
		ready := h.last.Add(h.delay)
		if h.pausedUntil.After(ready) {
			ready = h.pausedUntil
		}
		if !now.Before(ready) {
			h.last = now
			l.mu.Unlock()
			return now, nil
		}
		l.mu.Unlock()

		// Check again afterwards, since the host may have throttled us meanwhile
		timer := time.NewTimer(ready.Sub(now))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
	}
}

// answered registers that the host gave a usable answer
func (l *limiter) answered(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.host(name).throttled = 0
}

// throttledBy registers that the host refused a request sent at the given time.
// The delay is doubled if the host answered since last time. If it didn't, we
// are likely still being penalized, so only the pause gets longer.
func (l *limiter) throttledBy(name string, sent time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	h := l.host(name)
	if !sent.After(h.throttledAt) {
		// Sent before we slowed down, so it says nothing about the new pace
		return
	}
	if h.throttled == 0 {
		h.delay = min(max(2*h.delay, minSlowedDelay), max(maxDelay, l.delay))
		h.cooldown = l.cooldown
	} else {
		h.cooldown *= 2
	}
	h.throttled++
	h.throttledAt = time.Now()
	h.pausedUntil = h.throttledAt.Add(h.cooldown)
}
