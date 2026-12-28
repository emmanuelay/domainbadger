package app

import (
	"context"
	"strings"
	"testing"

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

	// One lookup completes, the others block until cancelled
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

func TestProcessSlowServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// More blocked .com lookups than workers shouldn't stop the .se lookup
	domains := append(strings.Fields(strings.Repeat("blocked.com ", 100)), "done.se")
	lookup := func(ctx context.Context, domain string) DomainLookupResult {
		if domain == "blocked.com" {
			<-ctx.Done()
			return DomainLookupResult{Domain: domain, Error: ctx.Err()}
		}
		return DomainLookupResult{Domain: domain}
	}

	count := 0
	process(ctx, domains, lookup, func(DomainLookupResult) {
		count++
		cancel()
	})
	if count != 1 {
		t.Errorf("Expected 1 result, got %d", count)
	}
}

func TestObtainable(t *testing.T) {
	tests := []struct {
		name   string
		result DomainLookupResult
		want   bool
	}{
		{"available", DomainLookupResult{Available: true}, true},
		{"for sale", DomainLookupResult{ForSale: "EUR 999"}, true},
		{"failed lookup", DomainLookupResult{Error: context.DeadlineExceeded}, true},
		{"registered", DomainLookupResult{}, false},
		{"failed for-sale check", DomainLookupResult{ForSale: forSaleUnknown}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := obtainable(tt.result); got != tt.want {
				t.Errorf("Expected %v, got %v", tt.want, got)
			}
		})
	}
}
