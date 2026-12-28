package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/emmanuelay/domainbadger/internal/proxy"
	"github.com/emmanuelay/domainbadger/internal/registry"
	"github.com/zonedb/zonedb"
)

// Configuration ...
type Configuration struct {
	AllCharacters  bool
	Alpha          bool
	AlphaNumeric   bool
	Numeric        bool
	CustomRange    string
	Delay          int64  // Milliseconds between requests to the same server
	Details        bool   // Get dates and registrant for all registered domains
	ForSale        bool   // Only show domains that are available or for sale
	MaxLookups     int    // Zero means no limit
	Proxy          string // URL of a proxy for all lookups, empty for none
	ProxyFile      string // File with proxies to pick from at random, empty for none
	ProxyDownload  bool   // Download public proxies to pick from at random
	TLD            []string
	SearchPatterns []string
}

var (
	// Letters, digits, hyphens and wildcards. Max 63 characters, no outer hyphens.
	patternRegex = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)
	rangeRegex   = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func isValidPattern(pattern string) bool {
	return patternRegex.MatchString(pattern)
}

func isValidRange(customRange string) bool {
	return rangeRegex.MatchString(customRange)
}

// ParseTLDs splits a comma separated list of TLDs
func ParseTLDs(list string) []string {
	tlds := strings.Split(list, ",")
	for i, tld := range tlds {
		tlds[i] = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tld), "."))
	}
	return tlds
}

// ValidateConfiguration validates the provided configuration
func ValidateConfiguration(config Configuration) error {
	if len(config.CustomRange) > 0 && !isValidRange(config.CustomRange) {
		return fmt.Errorf("invalid custom characters specified: '%v'", config.CustomRange)
	}

	if config.Delay < 0 {
		return errors.New("delay can't be negative")
	}

	if config.MaxLookups < 0 {
		return errors.New("max can't be negative")
	}

	if config.Proxy != "" {
		if _, err := proxy.New(config.Proxy); err != nil {
			return err
		}
	}

	proxyFlags := []string{}
	if config.Proxy != "" {
		proxyFlags = append(proxyFlags, "--proxy")
	}
	if config.ProxyFile != "" {
		proxyFlags = append(proxyFlags, "--proxy-file")
	}
	if config.ProxyDownload {
		proxyFlags = append(proxyFlags, "--proxy-download")
	}
	if len(proxyFlags) > 1 {
		return fmt.Errorf("%v can't be used together", strings.Join(proxyFlags, " and "))
	}
	if len(proxyFlags) > 0 && config.ForSale {
		return fmt.Errorf("--for-sale can't be used with %v, since the for-sale check uses DNS, which bypasses the proxy", proxyFlags[0])
	}

	for _, tld := range config.TLD {
		if !zonedb.IsZone(tld) {
			return fmt.Errorf("invalid TLD specified: '%v'", tld)
		}

		if server, rdapURL := registry.Services(tld); server == "" && rdapURL == "" {
			return fmt.Errorf("unsupported TLD, no known whois-server or RDAP service: '%v'", tld)
		}
	}

	if len(config.SearchPatterns) == 0 {
		return errors.New("no search patterns provided")
	}

	for _, search := range config.SearchPatterns {
		if !isValidPattern(search) {
			return fmt.Errorf("invalid search pattern: '%v'", search)
		}
	}

	return nil
}

// GetCharacters returns the character range based on configuration flags
func (c *Configuration) GetCharacters() string {
	const (
		alphabet = "abcdefghijklmnopqrstuvwxyz"
		numerals = "0123456789"
		hyphen   = "-"
		all      = alphabet + numerals + hyphen
	)

	// Priority order: custom > numeric > alphanum > alpha > all (default)
	if len(c.CustomRange) > 0 {
		return c.CustomRange
	}

	if c.Numeric {
		return numerals
	}

	if c.AlphaNumeric {
		return alphabet + numerals
	}

	if c.Alpha {
		return alphabet
	}

	// Default to all characters (when no specific flag is set, or --all is specified)
	return all
}
