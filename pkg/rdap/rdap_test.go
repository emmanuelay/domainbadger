package rdap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookup(t *testing.T) {
	const registered = `{
		"objectClassName": "domain",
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
		want        Domain
		err         error
	}{
		{"registered", 200, "application/rdap+json", registered, Domain{"2030-01-01T00:00:00Z", "2025-01-01T00:00:00Z", "Example Inc"}, nil},
		{"not found", 404, "application/rdap+json", `{"errorCode": 404}`, Domain{}, ErrNotFound},
		{"not found without body", 404, "", "", Domain{}, ErrNotFound},
		{"wrong url", 404, "text/html", "<html>", Domain{}, errOther},
		{"rate limited", 429, "application/rdap+json", "", Domain{}, ErrLimitExceeded},
		{"server error", 500, "application/rdap+json", "{}", Domain{}, errOther},
		{"not a domain", 200, "application/json", "{}", Domain{}, errOther},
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
				if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrLimitExceeded) {
					t.Errorf("Expected a generic error, got %v", err)
				}
			} else if !errors.Is(err, tt.err) {
				t.Errorf("Expected error %v, got %v", tt.err, err)
			}
			if got != tt.want {
				t.Errorf("Expected %+v, got %+v", tt.want, got)
			}
		})
	}
}
