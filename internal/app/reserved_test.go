package app

import (
	"testing"

	"github.com/emmanuelay/whois"
)

func TestReserved(t *testing.T) {
	const reply = "Domain Name: example.music\n\n>>> This name is not available for registration:\n>>> Blocked by GlobalBlock\n"
	for name, result := range map[string]DomainLookupResult{
		"whois": parseWhois("example.music", reply),
		"rdap":  rdapResult("example.music", nil, whois.ErrReserved),
	} {
		if !result.Reserved || result.Available || result.Error != nil {
			t.Errorf("%v: unexpected result %+v", name, result)
		}
		if obtainable(result) {
			t.Errorf("%v: --for-sale should not show reserved domains", name)
		}
	}
}
