package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/emmanuelay/domainbadger/internal/config"
	"github.com/emmanuelay/domainbadger/pkg/combinations"
	"github.com/olekukonko/tablewriter"
	"github.com/schollz/progressbar/v3"
)

const maxWorkers = 20

// Run looks up all combinations and prints the results. If the context is
// cancelled, the results collected so far are printed.
func Run(ctx context.Context, cfg config.Configuration) error {
	characters := cfg.GetCharacters()

	count := combinations.Count(characters, cfg.SearchPatterns, cfg.TLD)
	if cfg.MaxLookups > 0 && count > cfg.MaxLookups {
		return fmt.Errorf("the search expands to more than %d combinations, use fewer wildcards or characters, or raise the limit with --max", cfg.MaxLookups)
	}

	domains := combinations.GenerateDomainCombinations(characters, cfg.SearchPatterns, cfg.TLD)
	if len(domains) == 0 {
		return errors.New("the search doesn't match any valid domain names")
	}
	fmt.Printf("Generated %d unique combinations\n", len(domains))

	limit := newLimiter(time.Duration(cfg.Delay) * time.Millisecond)
	lookup := func(ctx context.Context, domain string) DomainLookupResult {
		return lookupDomain(ctx, limit, domain)
	}

	bar := progressbar.Default(int64(len(domains)), "Querying")
	rows := [][]string{}
	process(ctx, domains, lookup, func(result DomainLookupResult) {
		_ = bar.Add(1)
		rows = append(rows, tableRow(result))
	})
	_ = bar.Exit()

	if len(rows) > 0 {
		table := tablewriter.NewWriter(os.Stdout)
		table.Header([]string{"domain", "available", "error", "expires at", "last renewed", "registrant"})
		if err := table.Bulk(rows); err != nil {
			return fmt.Errorf("failed creating table: %w", err)
		}
		if err := table.Render(); err != nil {
			return fmt.Errorf("failed printing table: %w", err)
		}
	}

	if len(rows) < len(domains) {
		return fmt.Errorf("interrupted, completed %d of %d lookups", len(rows), len(domains))
	}
	return nil
}

// process looks up domains concurrently. onResult is called from the calling
// goroutine, once for every completed lookup.
func process(ctx context.Context, domains []string, lookup func(context.Context, string) DomainLookupResult, onResult func(DomainLookupResult)) {
	jobs := make(chan string)
	results := make(chan DomainLookupResult)

	go func() {
		defer close(jobs)
		for _, domain := range domains {
			select {
			case jobs <- domain:
			case <-ctx.Done():
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for range min(maxWorkers, len(domains)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for domain := range jobs {
				result := lookup(ctx, domain)
				if result.Error != nil && ctx.Err() != nil {
					// Aborted, so the error says nothing about the domain
					return
				}
				results <- result
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	for result := range results {
		onResult(result)
	}
}

func tableRow(result DomainLookupResult) []string {
	switch {
	case result.Available:
		return []string{result.Domain, "✅", "", "-", "-", "-"}
	case result.Error != nil:
		return []string{result.Domain, "❌", result.Error.Error(), result.ExpirationDate, result.UpdatedDate, result.Registrant}
	default:
		return []string{result.Domain, "🛑", "", result.ExpirationDate, result.UpdatedDate, result.Registrant}
	}
}
