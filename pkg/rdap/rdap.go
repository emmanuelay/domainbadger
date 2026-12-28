// Package rdap performs lookups using the Registration Data Access Protocol,
// the HTTP based successor to WHOIS.
package rdap

import (
	"context"
	"encoding/json"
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
// the domain is not registered, or whois.ErrReserved if it can't be either.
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

	if res.StatusCode == http.StatusTooManyRequests {
		return nil, whois.ErrThrottled
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("failed reading rdap response: %w", err)
	}

	switch {
	case res.StatusCode == http.StatusOK:
		return whois.ParseRDAP(body)
	case res.StatusCode == http.StatusNotFound && isRDAPNotFound(res):
		if isReserved(body) {
			return nil, whois.ErrReserved
		}
		return nil, whois.ErrNotFound
	case res.StatusCode == http.StatusForbidden && whois.ClassifyResponse(string(body)) == whois.StatusThrottled:
		// GoDaddy Registry (ex. .club) throttles with this status and an HTML page
		return nil, whois.ErrThrottled
	}
	return nil, fmt.Errorf("unexpected rdap response: %v", res.Status)
}

// isReserved reports whether a "not found" reply says that the domain can't be
// registered. The notices are ignored, since they hold the terms of use.
func isReserved(body []byte) bool {
	var reply struct {
		Title       string   `json:"title"`
		Description []string `json:"description"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return false
	}
	return whois.ClassifyResponse(strings.Join(reply.Description, "\n")) == whois.StatusReserved ||
		whois.ClassifyResponse(reply.Title) == whois.StatusReserved
}

// isRDAPNotFound tells an answer about the domain, which is JSON or has no body
// (RFC 7480, section 5.3), from a generic error page caused by a wrong URL
func isRDAPNotFound(res *http.Response) bool {
	return res.ContentLength == 0 || strings.Contains(res.Header.Get("Content-Type"), "json")
}
