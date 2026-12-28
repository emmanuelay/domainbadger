package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/emmanuelay/domainbadger/internal/config"
	"github.com/emmanuelay/domainbadger/internal/proxy"
	"github.com/emmanuelay/domainbadger/internal/registry"
	"github.com/emmanuelay/domainbadger/pkg/combinations"
	"github.com/olekukonko/tablewriter"
	"github.com/schollz/progressbar/v3"
)

// workersPerServer is the number of concurrent lookups for each registry server.
// Requests are spaced out by the limiter, so most workers wait or query DNS.
const workersPerServer = 20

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

	client := newClient(time.Duration(cfg.Delay)*time.Millisecond, cfg.Details)
	if cfg.Proxy != "" {
		p, err := proxy.New(cfg.Proxy)
		if err != nil {
			return err
		}
		client.useProxy(p)
	}
	pool, err := loadPool(ctx, cfg)
	if err != nil {
		return err
	}
	if pool != nil {
		for _, tld := range cfg.TLD {
			if _, rdapURL := registry.Services(tld); !verifiable(rdapURL) {
				fmt.Printf("Results for .%s can be forged by the proxies, since its registry has no known encrypted service\n", tld)
			}
		}
		client.usePool(pool)
	}

	bar := progressbar.Default(int64(len(domains)), "Querying")
	rows := [][]string{}
	completed, hidden, unchecked := 0, 0, 0
	process(ctx, domains, client.lookup, func(result DomainLookupResult) {
		_ = bar.Add(1)
		completed++
		if cfg.ForSale && !obtainable(result) {
			hidden++
			if result.ForSale == forSaleUnknown {
				unchecked++
			}
			return
		}
		rows = append(rows, tableRow(result))
	})
	_ = bar.Exit()

	if len(rows) > 0 {
		table := tablewriter.NewWriter(os.Stdout)
		table.Header([]string{"domain", "available", "error", "expires at", "last renewed", "registrant", "for sale"})
		if err := table.Bulk(rows); err != nil {
			return fmt.Errorf("failed creating table: %w", err)
		}
		if err := table.Render(); err != nil {
			return fmt.Errorf("failed printing table: %w", err)
		}
	}

	if hidden > 0 {
		fmt.Printf("Registered or reserved domains not shown: %d", hidden)
		if unchecked > 0 {
			fmt.Printf(" (for-sale check failed for %d)", unchecked)
		}
		fmt.Println()
	}

	if completed < len(domains) {
		return fmt.Errorf("interrupted, completed %d of %d lookups", completed, len(domains))
	}
	return nil
}

// loadPool returns the proxies to pick from, or nil if a list isn't used
func loadPool(ctx context.Context, cfg config.Configuration) (*proxy.Pool, error) {
	switch {
	case cfg.ProxyFile != "":
		pool, skipped, err := proxy.ReadPool(cfg.ProxyFile)
		if err != nil {
			return nil, err
		}
		fmt.Printf("Using %d proxies from %s\n", pool.Len(), cfg.ProxyFile)
		if skipped > 0 {
			fmt.Printf("Skipped %d lines that are malformed or have an unsupported proxy type\n", skipped)
		}
		return pool, nil
	case cfg.ProxyDownload:
		pool, err := proxy.DownloadPool(ctx)
		if err != nil {
			return nil, err
		}
		fmt.Printf("Downloaded %d public proxies\n", pool.Len())
		return pool, nil
	}
	return nil, nil
}

// process looks up domains concurrently. Each registry server has its own
// workers, so that a slow server doesn't hold up the others. onResult is called
// from the calling goroutine, once for every completed lookup.
func process(ctx context.Context, domains []string, lookup func(context.Context, string) DomainLookupResult, onResult func(DomainLookupResult)) {
	groups := map[string][]string{}
	for _, domain := range domains {
		host := registryHost(domain)
		groups[host] = append(groups[host], domain)
	}

	results := make(chan DomainLookupResult)
	var wg sync.WaitGroup
	for _, group := range groups {
		jobs := make(chan string, len(group))
		for _, domain := range group {
			jobs <- domain
		}
		close(jobs)

		for range min(workersPerServer, len(group)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for domain := range jobs {
					if ctx.Err() != nil {
						return
					}
					result := lookup(ctx, domain)
					if result.Error != nil && ctx.Err() != nil {
						// Aborted, so the error says nothing about the domain
						return
					}
					results <- result
				}
			}()
		}
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	for result := range results {
		onResult(result)
	}
}

// obtainable reports whether a domain is available or for sale. Failed lookups
// are included, since the domain may be available.
func obtainable(result DomainLookupResult) bool {
	return result.Available || result.Error != nil ||
		(result.ForSale != "" && result.ForSale != forSaleUnknown)
}

func tableRow(result DomainLookupResult) []string {
	switch {
	case result.Available:
		return []string{result.Domain, "✅", "", "-", "-", "-", "-"}
	case result.Reserved:
		return []string{result.Domain, "🛑", "", "-", "-", "reserved, can't be registered", "-"}
	case result.Error != nil:
		return []string{result.Domain, "❌", result.Error.Error(), "", "", "", ""}
	default:
		return []string{result.Domain, "🛑", "", result.ExpirationDate, result.UpdatedDate, result.Registrant, result.ForSale}
	}
}
