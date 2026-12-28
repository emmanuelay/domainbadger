package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/emmanuelay/domainbadger/internal/config"
)

func TestProcess(t *testing.T) {
	domains := strings.Fields(strings.Repeat("example.com ", 100))
	lookup := func(_ context.Context, domain string) DomainLookupResult {
		return DomainLookupResult{Domain: domain, Available: true}
	}

	count := 0
	process(context.Background(), domains, lookup, func(DomainLookupResult) { count++ })
	if count != len(domains) {
		t.Errorf("Expected %d results, got %d", len(domains), count)
	}
}

func TestProcessCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The first lookup completes, the others block until cancelled
	domains := append([]string{"done.com"}, strings.Fields(strings.Repeat("blocked.com ", 100))...)
	lookup := func(ctx context.Context, domain string) DomainLookupResult {
		if domain == "done.com" {
			return DomainLookupResult{Domain: domain, Available: true}
		}
		<-ctx.Done()
		return DomainLookupResult{Domain: domain, Error: ctx.Err()}
	}

	got := []string{}
	process(ctx, domains, lookup, func(result DomainLookupResult) {
		got = append(got, result.Domain)
		cancel()
	})
	if len(got) != 1 || got[0] != "done.com" {
		t.Errorf("Expected only the completed lookup, got %v", got)
	}
}

func TestRunRejects(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Configuration
		want string
	}{
		{"too many", config.Configuration{SearchPatterns: []string{"_____"}, TLD: []string{"com"}, MaxLookups: 1000}, "--max"},
		{"nothing valid", config.Configuration{CustomRange: "-", SearchPatterns: []string{"_a"}, TLD: []string{"com"}}, "valid domain names"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Run(context.Background(), tt.cfg)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestLimiter(t *testing.T) {
	const delay = 40 * time.Millisecond
	limit := newLimiter(delay)
	ctx := context.Background()

	start := time.Now()
	for range 3 {
		if err := limit.wait(ctx, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 2*delay {
		t.Errorf("Expected requests to be spaced out, took %v", elapsed)
	}

	limit = newLimiter(time.Hour)
	limit.wait(ctx, "a")
	if err := limit.wait(ctx, "b"); err != nil {
		t.Error("Hosts should be limited separately, got", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := limit.wait(cancelled, "a"); err == nil {
		t.Error("Expected an error when cancelled")
	}
}
