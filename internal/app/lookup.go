package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"

	"github.com/emmanuelay/domainbadger/pkg/rdap"
	"github.com/emmanuelay/domainbadger/pkg/whois"
	whoisparser "github.com/likexian/whois-parser"
	"github.com/zonedb/zonedb"
)

// lookupDomain looks up a domain using WHOIS. RDAP is used if the TLD has no
// whois-server, or if the server doesn't give a usable answer.
func lookupDomain(ctx context.Context, limit *limiter, domain string) DomainLookupResult {
	zone := zonedb.PublicZone(domain)
	if zone == nil {
		return DomainLookupResult{Domain: domain, Error: errors.New("unknown TLD")}
	}

	server, rdapURLs := zone.WhoisServer(), zone.RDAPURLs()
	if server == "" && len(rdapURLs) == 0 {
		return DomainLookupResult{Domain: domain, Error: fmt.Errorf("no known whois-server or RDAP service for '%v'", zone.Domain)}
	}

	var result DomainLookupResult
	if server != "" {
		var usable bool
		result, usable = lookupWhois(ctx, limit, server, domain)
		if usable || len(rdapURLs) == 0 || ctx.Err() != nil {
			return result
		}
	}

	rdapResult := lookupRDAP(ctx, limit, rdapURLs[0], domain)
	if rdapResult.Error != nil && result.Error != nil {
		rdapResult.Error = fmt.Errorf("%w (whois: %w)", rdapResult.Error, result.Error)
	}
	return rdapResult
}

func lookupWhois(ctx context.Context, limit *limiter, server, domain string) (result DomainLookupResult, usable bool) {
	if err := limit.wait(ctx, server); err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, false
	}
	response, err := whois.Lookup(ctx, net.JoinHostPort(server, "43"), domain)
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, false
	}
	result = parseWhois(domain, response)
	return result, !errors.Is(result.Error, whoisparser.ErrDomainDataInvalid)
}

// parseWhois interprets a whois response. A response that can't be parsed
// (ex. query limit exceeded) is reported as an error, since it says nothing
// about whether the domain is registered.
func parseWhois(domain string, response []byte) DomainLookupResult {
	info, err := whoisparser.Parse(string(response))
	if errors.Is(err, whoisparser.ErrNotFoundDomain) {
		return DomainLookupResult{Domain: domain, Available: true}
	}

	result := DomainLookupResult{Domain: domain, Error: err}
	if info.Domain != nil {
		result.ExpirationDate = info.Domain.ExpirationDate
		result.UpdatedDate = info.Domain.UpdatedDate
	}
	if info.Registrant != nil {
		result.Registrant = info.Registrant.Name
	}
	return result
}

func lookupRDAP(ctx context.Context, limit *limiter, baseURL, domain string) DomainLookupResult {
	host := baseURL
	if u, err := url.Parse(baseURL); err == nil {
		host = u.Host
	}
	if err := limit.wait(ctx, host); err != nil {
		return DomainLookupResult{Domain: domain, Error: err}
	}

	info, err := rdap.Lookup(ctx, baseURL, domain)
	if errors.Is(err, rdap.ErrNotFound) {
		return DomainLookupResult{Domain: domain, Available: true}
	}
	return DomainLookupResult{
		Domain:         domain,
		Error:          err,
		ExpirationDate: info.ExpirationDate,
		UpdatedDate:    info.UpdatedDate,
		Registrant:     info.Registrant,
	}
}
