package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/emmanuelay/domainbadger/pkg/rdap"
	port43 "github.com/emmanuelay/domainbadger/pkg/whois"
	"github.com/emmanuelay/whois"
	"github.com/zonedb/zonedb"
)

// lookupDomain looks up a domain and, if it's registered, checks whether it's
// advertised for sale
func lookupDomain(ctx context.Context, limit *limiter, domain string) DomainLookupResult {
	result := lookupRegistration(ctx, limit, domain)
	if result.Available || result.Error != nil {
		return result
	}

	sale, err := whois.LookupForSale(ctx, domain)
	if err != nil {
		result.ForSale = "unknown"
	} else if sale != nil {
		result.ForSale = describeForSale(sale)
	}
	return result
}

// lookupRegistration looks up a domain using WHOIS. RDAP is used if the TLD has no
// whois-server, or if the server doesn't give a usable answer.
func lookupRegistration(ctx context.Context, limit *limiter, domain string) DomainLookupResult {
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
		rdapResult.Error = fmt.Errorf("RDAP failed (%w), WHOIS failed (%w)", rdapResult.Error, result.Error)
	}
	return rdapResult
}

// lookupWhois reports usable as false if the response doesn't tell whether the
// domain is registered (ex. query limit exceeded)
func lookupWhois(ctx context.Context, limit *limiter, server, domain string) (result DomainLookupResult, usable bool) {
	if err := limit.wait(ctx, server); err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, false
	}
	response, err := port43.Lookup(ctx, net.JoinHostPort(server, "43"), domain)
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}, false
	}
	result = parseWhois(domain, string(response))
	return result, result.Error == nil
}

func parseWhois(domain, response string) DomainLookupResult {
	info := whois.NewLexer(response).ParseToWhoisInfo()

	switch info.Status {
	case whois.StatusNotFound, whois.StatusAvailable:
		return DomainLookupResult{Domain: domain, Available: true}
	case whois.StatusThrottled:
		return DomainLookupResult{Domain: domain, Error: whois.ErrThrottled}
	}
	if !hasRecord(info) {
		return DomainLookupResult{Domain: domain, Error: whois.ErrNoData}
	}
	return registeredResult(domain, info)
}

// hasRecord tells a registration record from any other text sent by the server
func hasRecord(info *whois.WhoisInfo) bool {
	if d := info.Domain; d != nil &&
		(len(d.NameServers) > 0 || len(d.Status) > 0 || d.CreatedDate != "" || d.ExpirationDate != "") {
		return true
	}
	return info.Registrar != nil && (info.Registrar.Name != "" || info.Registrar.ID != "")
}

func registeredResult(domain string, info *whois.WhoisInfo) DomainLookupResult {
	result := DomainLookupResult{Domain: domain}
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
	if errors.Is(err, whois.ErrNotFound) {
		return DomainLookupResult{Domain: domain, Available: true}
	}
	if err != nil {
		return DomainLookupResult{Domain: domain, Error: err}
	}
	return registeredResult(domain, info)
}

// describeForSale summarises a for-sale marker (RFC 10023). The content is
// written by the domain holder, and has been sanitized by the whois package.
func describeForSale(sale *whois.ForSale) string {
	parts := []string{}
	for _, price := range sale.Prices {
		parts = append(parts, price.Currency+" "+price.Amount)
	}
	parts = append(parts, sale.URIs...)
	if len(parts) == 0 {
		parts = sale.Texts
	}
	if len(parts) == 0 {
		return "yes"
	}
	return strings.Join(parts, ", ")
}
