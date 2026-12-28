// Package rdap performs lookups using the Registration Data Access Protocol,
// the HTTP based successor to WHOIS.
package rdap

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/emmanuelay/whois"
)

const maxResponseSize = 1 << 20

// Timeout is the time limit of a lookup
const Timeout = 10 * time.Second

var defaultClient = &http.Client{Timeout: Timeout}

// Lookup queries an RDAP service for a domain. It returns whois.ErrNotFound if
// the domain is not registered.
func Lookup(ctx context.Context, baseURL, domain string) (*whois.WhoisInfo, error) {
	return LookupVia(ctx, defaultClient, baseURL, domain)
}

// LookupVia is like Lookup, but sends the request with the given client
func LookupVia(ctx context.Context, client *http.Client, baseURL, domain string) (*whois.WhoisInfo, error) {
	endpoint := strings.TrimSuffix(baseURL, "/") + "/domain/" + url.PathEscape(domain)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed creating rdap request: %w", err)
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")

	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed rdap request: %w", err)
	}
	defer res.Body.Close()

	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		return nil, whois.ErrThrottled
	case res.StatusCode == http.StatusNotFound && isRDAPNotFound(res):
		return nil, whois.ErrNotFound
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("unexpected rdap response: %v", res.Status)
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("failed reading rdap response: %w", err)
	}
	return whois.ParseRDAP(body)
}

// isRDAPNotFound tells an answer about the domain, which is JSON or has no body
// (RFC 7480, section 5.3), from a generic error page caused by a wrong URL
func isRDAPNotFound(res *http.Response) bool {
	return res.ContentLength == 0 || strings.Contains(res.Header.Get("Content-Type"), "json")
}
