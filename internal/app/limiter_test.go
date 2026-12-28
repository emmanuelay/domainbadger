package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func mustWait(t *testing.T, l *limiter, host string) time.Time {
	t.Helper()
	sent, err := l.wait(context.Background(), host)
	if err != nil {
		t.Fatal(err)
	}
	return sent
}

func TestLimiterSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter(time.Second)
		first := mustWait(t, l, "a")
		if sent := mustWait(t, l, "b"); !sent.Equal(first) {
			t.Error("Hosts should be limited separately")
		}
		if got := mustWait(t, l, "a").Sub(first); got != time.Second {
			t.Errorf("Expected 1s between requests, got %v", got)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := l.wait(ctx, "a"); !errors.Is(err, context.Canceled) {
			t.Errorf("Expected an error when cancelled, got %v", err)
		}
	})
}

func TestLimiterThrottled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter(time.Second)
		first := mustWait(t, l, "a")

		// Already in line when the host throttles us
		waiting := make(chan time.Time)
		go func() { waiting <- mustWait(t, l, "a") }()
		synctest.Wait()

		l.throttledBy("a", first)
		l.throttledBy("a", first) // same burst, counts once
		sent := <-waiting
		if got := sent.Sub(first); got != initialCooldown {
			t.Errorf("Expected a pause of %v, got %v", initialCooldown, got)
		}

		l.answered("a")
		if got := mustWait(t, l, "a").Sub(sent); got != 2*time.Second {
			t.Errorf("Expected the delay to be doubled, got %v", got)
		}
	})
}

func TestLimiterGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter(time.Second)
		start := time.Now()
		for range maxThrottleCount {
			l.throttledBy("a", mustWait(t, l, "a"))
		}
		if got := time.Since(start); got != 75*time.Second { // 5+10+20+40
			t.Errorf("Expected growing pauses, took %v", got)
		}
		if _, err := l.wait(context.Background(), "a"); !errors.Is(err, errGaveUp) {
			t.Errorf("Expected to give up, got %v", err)
		}
	})
}
