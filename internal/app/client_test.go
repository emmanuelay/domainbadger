package app

import (
	"context"
	"errors"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/emmanuelay/domainbadger/internal/proxy"
	"github.com/emmanuelay/whois"
)

const (
	notFound  = "No match for \"EXAMPLE.COM\"."
	throttled = "Query rate limit exceeded"
)

// calls counts the queries made by a fake client
type calls struct{ whois, rdap, ns int }

// fakeClient answers whois-queries with the responses in order, repeating the last
func fakeClient(details, delegated bool, rdapErr error, responses ...string) (*client, *calls) {
	n := &calls{}
	c := newClient(time.Second, details)
	c.queryWhois = func(context.Context, string, string) ([]byte, error) {
		response := responses[min(n.whois, len(responses)-1)]
		n.whois++
		return []byte(response), nil
	}
	c.queryRDAP = func(context.Context, string, string) (*whois.WhoisInfo, error) {
		n.rdap++
		return nil, rdapErr
	}
	c.queryNS = func(context.Context, string) ([]*net.NS, error) {
		n.ns++
		if delegated {
			return []*net.NS{{Host: "ns.example.com."}}, nil
		}
		return nil, errors.New("no such host")
	}
	c.queryForSale = func(context.Context, string) (*whois.ForSale, error) { return &whois.ForSale{}, nil }
	return c, n
}

func TestLookupDNSCheck(t *testing.T) {
	const record = "Domain Name: EXAMPLE.COM\nRegistry Expiry Date: 2030-01-01T00:00:00Z\n"

	tests := []struct {
		name               string
		details, delegated bool
		response           string
		available          bool
		expires            string
		want               calls
	}{
		{"name servers", false, true, record, false, "", calls{ns: 1}},
		{"no name servers, registered", false, false, record, false, "2030-01-01T00:00:00Z", calls{ns: 1, whois: 1}},
		{"no name servers, available", false, false, notFound, true, "", calls{ns: 1, whois: 1}},
		{"details", true, true, record, false, "2030-01-01T00:00:00Z", calls{whois: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, n := fakeClient(tt.details, tt.delegated, nil, tt.response)
			got := c.lookup(context.Background(), "example.com")
			if got.Error != nil || got.Available != tt.available || got.ExpirationDate != tt.expires {
				t.Errorf("Unexpected result %+v", got)
			}
			if !got.Available && got.ForSale != "yes" {
				t.Errorf("Expected registered domain to be checked for sale, got %q", got.ForSale)
			}
			if *n != tt.want {
				t.Errorf("Expected queries %+v, got %+v", tt.want, *n)
			}
		})
	}
}

func TestLookupThrottled(t *testing.T) {
	// .se has no RDAP service, .com has both
	tests := []struct {
		name      string
		domains   []string
		rdapErr   error
		responses []string
		available bool // of the last domain
		want      calls
	}{
		{"retries", []string{"a.se"}, nil, []string{throttled, throttled, notFound}, true, calls{whois: 3}},
		{"stops retrying", []string{"a.se"}, nil, []string{throttled}, false, calls{whois: maxAttempts}},
		{"gives up on server", []string{"a.se", "b.se"}, nil, []string{throttled}, false, calls{whois: maxAttempts}},
		{"working server is retried", []string{"a.com", "b.com"}, nil, []string{notFound, throttled, notFound}, true, calls{whois: 3}},
		{"refusing server is replaced by RDAP", []string{"a.com", "b.com"}, whois.ErrNotFound, []string{throttled}, true, calls{whois: 1, rdap: 2}},
		{"both throttled", []string{"a.com"}, whois.ErrThrottled, []string{throttled, notFound}, true, calls{whois: 2, rdap: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, n := fakeClient(true, false, tt.rdapErr, tt.responses...)
				var got DomainLookupResult
				for _, domain := range tt.domains {
					got = c.lookup(context.Background(), domain)
				}
				if got.Available != tt.available || (got.Error == nil) != tt.available {
					t.Errorf("Unexpected result %+v", got)
				}
				if *n != tt.want {
					t.Errorf("Expected queries %+v, got %+v", tt.want, *n)
				}
			})
		})
	}
}

func TestRegistryServices(t *testing.T) {
	com, _ := registryServices("example.com")
	if com == "" {
		t.Fatal("Expected a whois-server for .com")
	}
	// za.com is registered under .com, but is also a zone
	if got, _ := registryServices("za.com"); got != com {
		t.Errorf("Expected %v, got %v", com, got)
	}
	if got, _ := registryServices("example.za.com"); got == com {
		t.Error("Names below za.com have their own registry")
	}
}

func TestWhoisQuery(t *testing.T) {
	for domain, want := range map[string]string{
		"example.co.jp": "example.co.jp/e",
		"example.com":   "example.com",
	} {
		c, _ := fakeClient(true, false, nil, notFound)
		var got string
		c.queryWhois = func(_ context.Context, _, query string) ([]byte, error) {
			got = query
			return []byte(notFound), nil
		}
		if result := c.askRegistry(context.Background(), domain); got != want || result.Domain != domain {
			t.Errorf("Expected query %q for %v, got %q and %+v", want, domain, got, result)
		}
	}
}

func TestServiceOverrides(t *testing.T) {
	tests := []struct{ domain, server, rdapURL string }{
		{"example.tv", "whois.nic.tv", "https://rdap.nic.tv/"},
		{"example.com.tw", "whois.twnic.net.tw", "https://ccrdap.twnic.tw/tw/"},
		{"example.ac.uk", "whois.nic.ac.uk", "https://rdap.centralnic.com/ac.uk/"},
		// The name itself is registered under .com
		{"mex.com", "whois.verisign-grs.com", "https://rdap.verisign.com/com/v1/"},
	}
	for _, tt := range tests {
		server, rdapURL := registryServices(tt.domain)
		if server != tt.server || rdapURL != tt.rdapURL {
			t.Errorf("%v: expected %v and %v, got %v and %v", tt.domain, tt.server, tt.rdapURL, server, rdapURL)
		}
	}
}

func TestLookupProxy(t *testing.T) {
	refused, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := refused.Addr().String()
	refused.Close()
	p, err := proxy.New("socks5://" + address)
	if err != nil {
		t.Fatal(err)
	}

	c, n := fakeClient(false, true, nil, "Domain Name: EXAMPLE.COM\nRegistry Expiry Date: 2030-01-01T00:00:00Z\n")
	c.queryForSale = func(context.Context, string) (*whois.ForSale, error) {
		t.Error("The for-sale check bypasses the proxy")
		return nil, nil
	}
	queryWhois := c.queryWhois
	c.useProxy(p)

	// Nothing is looked up directly when the proxy is down
	if result := c.lookup(t.Context(), "example.com"); result.Error == nil {
		t.Errorf("Expected an error, got %+v", result)
	}

	c.queryWhois = queryWhois
	result := c.lookup(t.Context(), "example.com")
	if result.Error != nil || result.ExpirationDate == "" || result.ForSale != forSaleUnknown {
		t.Errorf("Unexpected result %+v", result)
	}
	if n.ns != 0 {
		t.Error("The DNS check bypasses the proxy")
	}
}
