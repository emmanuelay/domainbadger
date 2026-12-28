package config

import (
	"slices"
	"strings"
	"testing"
)

func TestIsValidRange(t *testing.T) {
	if isValidRange("abcd") != true {
		t.Error("Proper range should be accepted")
	}

	if isValidRange("abcd!") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidRange("abcd*_") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidRange("!!abc") != false {
		t.Error("Leading invalid character should not be accepted")
	}

	if isValidRange("abc-def") != true {
		t.Error("Proper range should be accepted")
	}

}

func TestIsValidPattern(t *testing.T) {

	if isValidPattern("-domain") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain-") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain!") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain?") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain=") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain,") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain.") != false {
		t.Error("Invalid character should not be accepted")
	}

	if isValidPattern("domain") != true {
		t.Error("Domain should have been accepted")
	}

	if isValidPattern("domain-domain") != true {
		t.Error("Domain should have been accepted")
	}

	if isValidPattern("domain-domain-domain") != true {
		t.Error("Domain should have been accepted")
	}

	if isValidPattern("DoMaIn") != false {
		t.Error("Should not accept uppercase characters")
	}

	if isValidPattern("abcdefghijklmnopqrstuvwxyz1234567890abcdefghijklmnopqrstuvwxyz1234567890abcdefghijklmnopq") != false {
		t.Error("Too long domain should not be accepted")
	}

	if isValidPattern("abcdefghijklmnopqrstuvwxyz1234567890abcdefghijklmnopqrstuvwxyz") != true {
		t.Error("Maxed out domain name should be accepted")
	}

	if isValidPattern("x1") != true {
		t.Error("Minimal domain name should be accepted")
	}

	if isValidPattern("x-") != false {
		t.Error("Minimal domain name with invalid char should not be accepted")
	}
}

func TestIsValidPatternWildcards(t *testing.T) {
	for _, pattern := range []string{"_", "x", "a-_", "_-a", "h_ll_"} {
		if !isValidPattern(pattern) {
			t.Errorf("Should accept %q", pattern)
		}
	}
	for _, pattern := range []string{"", "_%", "!", "-_", "_-", strings.Repeat("_", 64)} {
		if isValidPattern(pattern) {
			t.Errorf("Should not accept %q", pattern)
		}
	}
}

func TestParseTLDs(t *testing.T) {
	if got := ParseTLDs("com, .SE,co.uk"); !slices.Equal(got, []string{"com", "se", "co.uk"}) {
		t.Errorf("Unexpected TLDs %q", got)
	}
}

func TestValidateConfigurationTLD(t *testing.T) {
	validate := func(tld string) error {
		return ValidateConfiguration(Configuration{TLD: []string{tld}, SearchPatterns: []string{"h_llo"}})
	}

	// whois, RDAP only, second level and punycode
	for _, tld := range []string{"com", "io", "dev", "co.uk", "xn--p1ai"} {
		if err := validate(tld); err != nil {
			t.Errorf("Should accept %q, got %v", tld, err)
		}
	}

	// empty, unknown, registered domain and no known service
	for _, tld := range []string{"", "zzzz", "google.com", "gr"} {
		if err := validate(tld); err == nil {
			t.Errorf("Should not accept %q", tld)
		}
	}
}

func TestValidateConfigurationProxy(t *testing.T) {
	validate := func(proxy string, forSale bool) error {
		return ValidateConfiguration(Configuration{Proxy: proxy, ForSale: forSale, TLD: []string{"com"}, SearchPatterns: []string{"h_llo"}})
	}
	if err := validate("socks5://127.0.0.1:1080", false); err != nil {
		t.Error(err)
	}
	if validate("127.0.0.1:1080", false) == nil {
		t.Error("Expected an error for a proxy without a scheme")
	}
	if validate("socks5://127.0.0.1:1080", true) == nil {
		t.Error("Expected an error for --for-sale with a proxy")
	}
}

func TestValidateConfigurationProxyFlags(t *testing.T) {
	const url, file = "socks5://127.0.0.1:1080", "proxies.txt"
	tests := []struct {
		config Configuration
		valid  bool
	}{
		{Configuration{ProxyFile: file}, true},
		{Configuration{ProxyDownload: true}, true},
		{Configuration{Proxy: url, ProxyFile: file}, false},
		{Configuration{Proxy: url, ProxyDownload: true}, false},
		{Configuration{ProxyFile: file, ProxyDownload: true}, false},
		{Configuration{ProxyFile: file, ForSale: true}, false},
		{Configuration{ProxyDownload: true, ForSale: true}, false},
	}
	for _, tt := range tests {
		tt.config.TLD = []string{"com"}
		tt.config.SearchPatterns = []string{"h_llo"}
		if err := ValidateConfiguration(tt.config); (err == nil) != tt.valid {
			t.Errorf("%+v: unexpected result %v", tt.config, err)
		}
	}
}
