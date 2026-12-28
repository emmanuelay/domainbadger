// Package rdap performs lookups using the Registration Data Access Protocol,
// the HTTP based successor to WHOIS.
package rdap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const maxResponseSize = 1 << 20

var (
	// ErrNotFound means that the domain is not registered
	ErrNotFound = errors.New("rdap: domain is not found")
	// ErrLimitExceeded means that the server refused due to too many requests
	ErrLimitExceeded = errors.New("rdap: query limit exceeded")
)

var client = &http.Client{Timeout: 10 * time.Second}

// Domain contains the registration data of a domain
type Domain struct {
	ExpirationDate string
	UpdatedDate    string
	Registrant     string
}

type response struct {
	ObjectClassName string `json:"objectClassName"`
	Events          []struct {
		Action string `json:"eventAction"`
		Date   string `json:"eventDate"`
	} `json:"events"`
	Entities []struct {
		Roles []string        `json:"roles"`
		VCard json.RawMessage `json:"vcardArray"`
	} `json:"entities"`
}

// Lookup queries an RDAP service for a domain
func Lookup(ctx context.Context, baseURL, domain string) (Domain, error) {
	endpoint := strings.TrimSuffix(baseURL, "/") + "/domain/" + url.PathEscape(domain)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Domain{}, fmt.Errorf("failed creating rdap request: %w", err)
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")

	res, err := client.Do(req)
	if err != nil {
		return Domain{}, fmt.Errorf("failed rdap request: %w", err)
	}
	defer res.Body.Close()

	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		return Domain{}, ErrLimitExceeded
	case res.StatusCode == http.StatusNotFound && isRDAPNotFound(res):
		return Domain{}, ErrNotFound
	case res.StatusCode != http.StatusOK:
		return Domain{}, fmt.Errorf("unexpected rdap response: %v", res.Status)
	}

	var body response
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&body); err != nil {
		return Domain{}, fmt.Errorf("failed reading rdap response: %w", err)
	}
	if body.ObjectClassName != "domain" {
		return Domain{}, errors.New("unexpected rdap response: not a domain")
	}

	result := Domain{}
	for _, event := range body.Events {
		switch event.Action {
		case "expiration":
			result.ExpirationDate = event.Date
		case "last changed":
			result.UpdatedDate = event.Date
		}
	}
	for _, entity := range body.Entities {
		if slices.Contains(entity.Roles, "registrant") {
			result.Registrant = fullName(entity.VCard)
		}
	}
	return result, nil
}

// isRDAPNotFound tells an answer about the domain, which is JSON or has no body
// (RFC 7480, section 5.3), from a generic error page caused by a wrong URL
func isRDAPNotFound(res *http.Response) bool {
	return res.ContentLength == 0 || strings.Contains(res.Header.Get("Content-Type"), "json")
}

// fullName extracts "fn" from a jCard: ["vcard", [["fn", {}, "text", "Name"], ...]]
func fullName(vcard json.RawMessage) string {
	var card []json.RawMessage
	if json.Unmarshal(vcard, &card) != nil || len(card) < 2 {
		return ""
	}
	var properties [][]any
	if json.Unmarshal(card[1], &properties) != nil {
		return ""
	}
	for _, property := range properties {
		if len(property) >= 4 && property[0] == "fn" {
			name, _ := property[3].(string)
			return name
		}
	}
	return ""
}
