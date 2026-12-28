package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/emmanuelay/domainbadger/pkg/rdap"
	port43 "github.com/emmanuelay/domainbadger/pkg/whois"
	"github.com/emmanuelay/whois"
	"github.com/zonedb/zonedb"
)

const (
	maxAttempts = 5
	dnsDelay    = 10 * time.Millisecond
	dnsTimeout  = 3 * time.Second
	dnsHost     = "dns"
)

// client looks up domains, and remembers how the servers behave
type client struct {
	limit    *limiter
	dnsLimit *limiter
	details  bool // always ask the registry, to get dates and registrant

	queryWhois   func(ctx context.Context, address, domain string) ([]byte, error)
	queryRDAP    func(ctx context.Context, baseURL, domain string) (*whois.WhoisInfo, error)
	queryNS      func(ctx context.Context, name string) ([]*net.NS, error)
	queryForSale func(ctx context.Context, domain string) (*whois.ForSale, error)

	mu       sync.Mutex
	answered map[string]bool // whois-servers that have given a usable answer
	refused  map[string]bool // whois-servers that only refuse, where RDAP works
}

func newClient(delay time.Duration, details bool) *client {
	return &client{
		limit:        newLimiter(delay),
		dnsLimit:     newLimiter(dnsDelay),
		details:      details,
		queryWhois:   port43.Lookup,
		queryRDAP:    rdap.Lookup,
		queryNS:      net.DefaultResolver.LookupNS,
		queryForSale: whois.LookupForSale,
		answered:     map[string]bool{},
		refused:      map[string]bool{},
	}
}

// lookup finds out if a domain is registered and, if it is, whether it's
// advertised for sale
func (c *client) lookup(ctx context.Context, domain string) DomainLookupResult {
	result := DomainLookupResult{Domain: domain}
	if c.details || !c.hasNameServers(ctx, domain) {
		result = c.lookupRegistration(ctx, domain)
	}
	if result.Available || result.Error != nil {
		return result
	}

	result.ForSale = forSaleUnknown
	if _, err := c.dnsLimit.wait(ctx, dnsHost); err != nil {
		return result
	}
	if sale, err := c.queryForSale(ctx, domain); err == nil {
		result.ForSale = describeForSale(sale)
	}
	return result
}

// hasNameServers checks DNS for name servers, which only registered domains
// have. The opposite isn't true: a domain without any may still be registered.
func (c *client) hasNameServers(ctx context.Context, domain string) bool {
	if _, err := c.dnsLimit.wait(ctx, dnsHost); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()

	// Rooted, so that search domains are not tried
	servers, _ := c.queryNS(ctx, domain+".")
	return len(servers) > 0
}

// lookupRegistration asks the registry, and tries again if it throttles us
func (c *client) lookupRegistration(ctx context.Context, domain string) DomainLookupResult {
	var result DomainLookupResult
	for range maxAttempts {
		result = c.askRegistry(ctx, domain)
		if !errors.Is(result.Error, whois.ErrThrottled) || ctx.Err() != nil {
			break
		}
	}
	return result
}

// askRegistry uses WHOIS. RDAP is used if the TLD has no whois-server, or if
// the server doesn't give a usable answer. A server that has answered before
// is slowed down when it throttles us, rather than moving the load to RDAP.
func (c *client) askRegistry(ctx context.Context, domain string) DomainLookupResult {
	server, rdapURL := registryServices(domain)
	if server == "" && rdapURL == "" {
		return DomainLookupResult{Domain: domain, Error: errors.New("no known whois-server or RDAP service")}
	}

	var whoisErr error
	var whoisSent time.Time
	if server != "" && !c.isRefused(server) {
		var result DomainLookupResult
		result, whoisSent = c.askWhois(ctx, server, domain)
		whoisErr = result.Error
		if whoisErr == nil {
			c.limit.answered(server)
			c.mark(c.answered, server)
			return result
		}
		throttled := errors.Is(whoisErr, whois.ErrThrottled)
		if throttled && (rdapURL == "" || c.hasAnswered(server)) {
			c.limit.throttledBy(server, whoisSent)
			return result
		}
		if rdapURL == "" || ctx.Err() != nil {
			return result
		}
	}

	host := hostOf(rdapURL)
	result, rdapSent := c.askRDAP(ctx, host, rdapURL, domain)
	throttled := errors.Is(whoisErr, whois.ErrThrottled)
	if result.Error == nil {
		c.limit.answered(host)
		if throttled {
			c.mark(c.refused, server)
		}
		return result
	}

	if errors.Is(result.Error, whois.ErrThrottled) {
		c.limit.throttledBy(host, rdapSent)
	}
	if throttled {
		c.limit.throttledBy(server, whoisSent)
	}
	if whoisErr != nil {
		result.Error = fmt.Errorf("RDAP failed (%w), WHOIS failed (%w)", result.Error, whoisErr)
	}
	return result
}

func (c *client) askWhois(ctx context.Context, server, domain string) (DomainLookupResult, time.Time) {
	sent, err := c.limit.wait(ctx, server)
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, sent
	}
	query := domain
	if server == "whois.jprs.jp" {
		query += "/e" // in English, since replies in Japanese can't be parsed
	}
	response, err := c.queryWhois(ctx, net.JoinHostPort(server, "43"), query)
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, sent
	}
	return parseWhois(domain, string(response)), sent
}

func (c *client) askRDAP(ctx context.Context, host, baseURL, domain string) (DomainLookupResult, time.Time) {
	sent, err := c.limit.wait(ctx, host)
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, sent
	}
	info, err := c.queryRDAP(ctx, baseURL, domain)
	if errors.Is(err, whois.ErrNotFound) {
		return DomainLookupResult{Domain: domain, Available: true}, sent
	}
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, sent
	}
	return registeredResult(domain, info), sent
}

func (c *client) mark(servers map[string]bool, server string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	servers[server] = true
}

func (c *client) hasAnswered(server string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.answered[server]
}

func (c *client) isRefused(server string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refused[server]
}

// serviceOverrides replaces services that are wrong in zonedb v1.0.5802. The
// ones listed there say "not found" for registered names, so those would be
// shown as available. An empty rdapURL keeps the one from zonedb. An entry also
// applies to the zones below it.
var serviceOverrides = map[string]struct{ server, rdapURL string }{
	// The replies of zonedb's whois-server can't be parsed, and its RDAP server
	// says "not found"
	"ac.uk":   {"whois.nic.ac.uk", "https://rdap.centralnic.com/ac.uk/"},
	"co.no":   {"whois.centralnic.com", ""},
	"in.net":  {"whois.nic.in.net", "https://rdap.radix.host/rdap/"},
	"mex.com": {"whois.centralnic.com", ""},
	"tv":      {"whois.nic.tv", ""},
	"tw":      {"whois.twnic.net.tw", ""}, // zonedb's belongs to APNIC
}

// registryServices returns the whois-server and RDAP base URL for a domain.
// Either is empty if unknown.
func registryServices(domain string) (server, rdapURL string) {
	// Leave out the name itself, since it can be a zone of its own (ex. za.com),
	// whose registry only knows about the names below it
	_, tld, _ := strings.Cut(domain, ".")
	zone := zonedb.PublicZone(tld)
	if zone == nil {
		return "", ""
	}
	if urls := zone.RDAPURLs(); len(urls) > 0 {
		rdapURL = urls[0]
	}
	server = zone.WhoisServer()
	for suffix := zone.Domain; suffix != ""; _, suffix, _ = strings.Cut(suffix, ".") {
		if override, ok := serviceOverrides[suffix]; ok {
			server = override.server
			if override.rdapURL != "" {
				rdapURL = override.rdapURL
			}
			break
		}
	}
	return server, rdapURL
}

// registryHost identifies the server that is asked first about a domain
func registryHost(domain string) string {
	server, rdapURL := registryServices(domain)
	if server != "" {
		return server
	}
	return hostOf(rdapURL)
}

func hostOf(baseURL string) string {
	if u, err := url.Parse(baseURL); err == nil {
		return u.Host
	}
	return baseURL
}
