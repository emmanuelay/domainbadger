package app

import (
	"strings"

	"github.com/emmanuelay/whois"
)

// parseWhois interprets a whois response. The error is set if the response
// doesn't tell whether the domain is registered.
func parseWhois(domain, response string) DomainLookupResult {
	info := whois.NewLexer(response).ParseToWhoisInfo()

	switch info.Status {
	case whois.StatusNotFound, whois.StatusAvailable:
		return DomainLookupResult{Domain: domain, Available: true}
	case whois.StatusReserved:
		return DomainLookupResult{Domain: domain, Reserved: true}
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

// describeForSale summarises a for-sale marker (RFC 10023). The content is
// written by the domain holder, and has been sanitized by the whois package.
// It returns an empty string if there is no marker.
func describeForSale(sale *whois.ForSale) string {
	if sale == nil {
		return ""
	}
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
