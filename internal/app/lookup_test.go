package app

import (
	"errors"
	"testing"

	"github.com/emmanuelay/whois"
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
		{"status only", "Domain: example.de\nStatus: connect\n", false, nil},
		{"query limit", "Query rate limit exceeded", false, whois.ErrThrottled},
		{"unparseable", "garbage", false, whois.ErrNoData},
		{"empty", "", false, whois.ErrNoData},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseWhois("example.com", tt.response)
			if got.Available != tt.available {
				t.Errorf("Expected available %v, got %v", tt.available, got.Available)
			}
			if !errors.Is(got.Error, tt.err) {
				t.Errorf("Expected error %v, got %v", tt.err, got.Error)
			}
		})
	}
}

func TestDescribeForSale(t *testing.T) {
	tests := []struct {
		name    string
		records []string
		want    string
	}{
		{"no marker", []string{"v=spf1 -all"}, ""},
		{"marker only", []string{"v=FORSALE1;"}, "yes"},
		{"code only", []string{"v=FORSALE1;fcod=ABC"}, "yes"},
		{"text", []string{"v=FORSALE1;ftxt=Call me"}, "Call me"},
		{"price and uri", []string{"v=FORSALE1;furi=https://example.com/buy", "v=FORSALE1;fval=EUR999", "v=FORSALE1;ftxt=Call me"}, "EUR 999, https://example.com/buy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeForSale(whois.ParseForSale(tt.records)); got != tt.want {
				t.Errorf("Expected %q, got %q", tt.want, got)
			}
		})
	}
}
