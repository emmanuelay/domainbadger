package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/emmanuelay/domainbadger/internal/proxy"
	"github.com/emmanuelay/domainbadger/pkg/rdap"
	port43 "github.com/emmanuelay/domainbadger/pkg/whois"
	"github.com/emmanuelay/whois"
)

const (
	// maxProxyAttempts is the number of proxies to try for each domain. More than
	// half of the public ones don't work.
	maxProxyAttempts = 15

	// newProxyAttempts is how many of those may be spent on finding new proxies,
	// when there are others that are known to work
	newProxyAttempts = 3
)

var errNoProxies = errors.New("no working proxies left")

// usePool sends each lookup through a random proxy. As with useProxy, DNS is no
// longer used.
func (c *client) usePool(pool *proxy.Pool) {
	c.noDNS = true
	c.pool = pool
	c.queryVia = queryVia
}

// askThroughPool asks the registry through one random proxy after another, until
// one of them gives an answer. The limiter still sets the pace for the server,
// but isn't told about throttling, since that applies to the proxy's address.
func (c *client) askThroughPool(ctx context.Context, domain string) DomainLookupResult {
	server, rdapURL := registryServices(domain)
	if server == "" && rdapURL == "" {
		return DomainLookupResult{Domain: domain, Error: errors.New("no known whois-server or RDAP service")}
	}
	host := server
	if verifiable(rdapURL) || server == "" {
		host = hostOf(rdapURL)
	}

	var lastErr error
	for attempt := 0; attempt < maxProxyAttempts; {
		p, rest := c.pool.Pick(host, attempt >= newProxyAttempts)
		if p == nil && rest == 0 {
			if lastErr == nil {
				return DomainLookupResult{Domain: domain, Error: errNoProxies}
			}
			return DomainLookupResult{Domain: domain, Error: fmt.Errorf("%w, the last one failed: %w", errNoProxies, lastErr)}
		}
		if p == nil {
			select {
			case <-time.After(rest):
				continue
			case <-ctx.Done():
				return DomainLookupResult{Domain: domain, Error: ctx.Err()}
			}
		}

		sent, err := c.limit.wait(ctx, host)
		if err != nil {
			return DomainLookupResult{Domain: domain, Error: err}
		}
		attempt++
		result := c.queryVia(ctx, p, server, rdapURL, domain)
		if result.Error == nil {
			c.pool.Answered(host, p)
			return result
		}
		if ctx.Err() != nil {
			return result
		}
		c.pool.Failed(host, p, sent)
		lastErr = result.Error
	}
	return DomainLookupResult{Domain: domain, Error: fmt.Errorf("failed through %d proxies: %w", maxProxyAttempts, lastErr)}
}

// verifiable reports whether answers from an RDAP service are protected by TLS,
// so that a proxy can't change them
func verifiable(rdapURL string) bool {
	return strings.HasPrefix(rdapURL, "https://")
}

// queryVia looks up a domain through a proxy that isn't trusted. RDAP is
// preferred, since WHOIS is plain text.
func queryVia(ctx context.Context, p *proxy.Proxy, server, rdapURL, domain string) DomainLookupResult {
	if verifiable(rdapURL) || server == "" {
		httpClient := p.HTTPClient(rdap.Timeout)
		defer httpClient.CloseIdleConnections()
		info, err := rdap.LookupVia(ctx, httpClient, rdapURL, domain)
		return rdapResult(domain, info, err)
	}

	response, err := port43.LookupVia(ctx, p.DialContext, net.JoinHostPort(server, "43"), whoisQuery(server, domain))
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}
	}
	if isWebPage(string(response)) {
		return DomainLookupResult{Domain: domain, Error: whois.ErrNoData}
	}
	return parseWhois(domain, string(response))
}

// isWebPage recognizes error pages from proxies. They often say "not found",
// which would make the domain look available.
func isWebPage(response string) bool {
	start := strings.ToLower(strings.TrimSpace(response))
	return strings.HasPrefix(start, "http/") || strings.HasPrefix(start, "<")
}
