package app

import (
	"errors"

	"github.com/emmanuelay/badger/pkg/whois"
	whoisparser "github.com/likexian/whois-parser"
)

func lookupDomain(domain string) DomainLookupResult {
	response, err := whois.Lookup(domain)
	return newLookupResult(domain, response, err)
}

// newLookupResult interprets a whois response. A response that can't be parsed
// (ex. query limit exceeded) is reported as an error, since it says nothing
// about whether the domain is registered.
func newLookupResult(domain string, response []byte, lookupErr error) DomainLookupResult {
	if lookupErr != nil {
		return DomainLookupResult{Domain: domain, Error: lookupErr}
	}

	info, err := whoisparser.Parse(string(response))
	if errors.Is(err, whoisparser.ErrNotFoundDomain) {
		return DomainLookupResult{Domain: domain, Available: true, WhoIs: info}
	}

	return DomainLookupResult{Domain: domain, Error: err, WhoIs: info}
}
