package rdap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emmanuelay/whois"
)

func TestLookup(t *testing.T) {
	const registered = `{
		"objectClassName": "domain",
		"ldhName": "example.com",
		"events": [
			{"eventAction": "expiration", "eventDate": "2030-01-01T00:00:00Z"},
			{"eventAction": "last changed", "eventDate": "2025-01-01T00:00:00Z"}
		],
		"entities": [{"roles": ["registrant"], "vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Example Inc"]]]}]
	}`
	errOther := errors.New("any other error")

	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		want        [3]string // expiration, updated, registrant
		err         error
	}{
		{"registered", 200, "application/rdap+json", registered, [3]string{"2030-01-01T00:00:00Z", "2025-01-01T00:00:00Z", "Example Inc"}, nil},
		{"not found", 404, "application/rdap+json", `{"errorCode": 404}`, [3]string{}, whois.ErrNotFound},
		{"not found without body", 404, "", "", [3]string{}, whois.ErrNotFound},
		{"reserved", 404, "application/rdap+json", `{"errorCode": 404, "title": "Not Found", "description": ["This name is not available for registration:", "Blocked by GlobalBlock"]}`, [3]string{}, whois.ErrReserved},
		{"reserved in the terms only", 404, "application/rdap+json", `{"errorCode": 404, "title": "Not Found", "notices": [{"title": "Terms", "description": ["Some names cannot be registered."]}]}`, [3]string{}, whois.ErrNotFound},
		{"throttled with 403", 403, "text/html", "<TITLE>Number of allowed queries exceeded.\n</TITLE>", [3]string{}, whois.ErrThrottled},
		{"forbidden", 403, "text/html", "<title>Forbidden</title>", [3]string{}, errOther},
		{"wrong url", 404, "text/html", "<html>", [3]string{}, errOther},
		{"rate limited", 429, "application/rdap+json", "", [3]string{}, whois.ErrThrottled},
		{"server error", 500, "application/rdap+json", "{}", [3]string{}, errOther},
		{"not a domain", 200, "application/json", "{}", [3]string{}, errOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/rdap/domain/example.com" {
					t.Errorf("Unexpected path %v", r.URL.Path)
				}
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			}))
			defer server.Close()

			got, err := Lookup(context.Background(), server.URL+"/rdap/", "example.com")
			if tt.err == errOther {
				if err == nil || errors.Is(err, whois.ErrNotFound) || errors.Is(err, whois.ErrThrottled) {
					t.Errorf("Expected a generic error, got %v", err)
				}
			} else if !errors.Is(err, tt.err) {
				t.Errorf("Expected error %v, got %v", tt.err, err)
			}
			if err != nil {
				return
			}
			if fields := [3]string{got.Domain.ExpirationDate, got.Domain.UpdatedDate, got.Registrant.Name}; fields != tt.want {
				t.Errorf("Expected %v, got %v", tt.want, fields)
			}
		})
	}
}
