package app

import (
	"errors"
	"testing"
	"time"

	whoisparser "github.com/likexian/whois-parser"
)

func TestNewLookupResult(t *testing.T) {
	errNetwork := errors.New("request timed out")

	tests := []struct {
		name      string
		response  string
		lookupErr error
		available bool
		err       error
	}{
		{"not found", "No match for \"EXAMPLE.COM\".", nil, true, nil},
		{"registered", "Domain Name: EXAMPLE.COM\nRegistrar: Example Inc\nCreation Date: 1995-08-14T04:00:00Z\n", nil, false, nil},
		{"query limit", "Query rate limit exceeded", nil, false, whoisparser.ErrDomainLimitExceed},
		{"unparseable", "garbage", nil, false, whoisparser.ErrDomainDataInvalid},
		{"network error", "", errNetwork, false, errNetwork},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newLookupResult("example.com", []byte(tt.response), tt.lookupErr)
			if got.Available != tt.available {
				t.Errorf("Expected available %v, got %v", tt.available, got.Available)
			}
			if !errors.Is(got.Error, tt.err) {
				t.Errorf("Expected error %v, got %v", tt.err, got.Error)
			}
		})
	}
}

func TestDelayDuration(t *testing.T) {
	if got := delayDuration(500); got != 500*time.Millisecond {
		t.Errorf("Expected 500ms, got %v", got)
	}
}
