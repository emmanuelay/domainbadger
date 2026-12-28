package app

import (
	"errors"
	"testing"

	whoisparser "github.com/likexian/whois-parser"
)

func TestParseWhois(t *testing.T) {
	tests := []struct {
		name      string
		response  string
		available bool
		err       error
	}{
		{"not found", "No match for \"EXAMPLE.COM\".", true, nil},
		{"registered", "Domain Name: EXAMPLE.COM\nRegistrar: Example Inc\nCreation Date: 1995-08-14T04:00:00Z\n", false, nil},
		{"query limit", "Query rate limit exceeded", false, whoisparser.ErrDomainLimitExceed},
		{"unparseable", "garbage", false, whoisparser.ErrDomainDataInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseWhois("example.com", []byte(tt.response))
			if got.Available != tt.available {
				t.Errorf("Expected available %v, got %v", tt.available, got.Available)
			}
			if !errors.Is(got.Error, tt.err) {
				t.Errorf("Expected error %v, got %v", tt.err, got.Error)
			}
		})
	}
}
