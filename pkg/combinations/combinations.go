// Package combinations expands search patterns into domain names.
package combinations

import (
	"math"
	"strings"
)

// Wildcard is the character replaced by each character in the set
const Wildcard = '_'

// Count returns the number of combinations the patterns expand to, before
// invalid names and duplicates are removed. It returns math.MaxInt if the
// number is too large to represent.
func Count(characters string, searchPatterns, tlds []string) int {
	setSize := len(uniqueRunes(characters))
	total := 0
	for _, pattern := range searchPatterns {
		n := len(tlds)
		for i := strings.Count(pattern, string(Wildcard)); i > 0; i-- {
			if setSize > 0 && n > math.MaxInt/setSize {
				return math.MaxInt
			}
			n *= setSize
		}
		if total > math.MaxInt-n {
			return math.MaxInt
		}
		total += n
	}
	return total
}

// GenerateNames returns every name produced by replacing the wildcards in the
// pattern with characters from the set. Names starting or ending with a hyphen
// can't be registered and are left out.
func GenerateNames(characters, searchPattern string) []string {
	set := uniqueRunes(characters)
	name := []rune(searchPattern)
	out := []string{}

	var expand func(pos int)
	expand = func(pos int) {
		if pos == len(name) {
			if s := string(name); !strings.HasPrefix(s, "-") && !strings.HasSuffix(s, "-") {
				out = append(out, s)
			}
			return
		}
		if name[pos] != Wildcard {
			expand(pos + 1)
			return
		}
		for _, r := range set {
			name[pos] = r
			expand(pos + 1)
		}
		name[pos] = Wildcard
	}
	expand(0)

	return out
}

// GenerateDomainCombinations expands all patterns for all TLDs, without
// duplicates. TLDs are interleaved, so that lookups are spread over servers.
func GenerateDomainCombinations(characters string, searchPatterns, tlds []string) []string {
	out := []string{}
	seen := map[string]struct{}{}

	for _, pattern := range searchPatterns {
		for _, name := range GenerateNames(characters, pattern) {
			for _, tld := range tlds {
				domain := name + "." + tld
				if _, ok := seen[domain]; ok {
					continue
				}
				seen[domain] = struct{}{}
				out = append(out, domain)
			}
		}
	}
	return out
}

func uniqueRunes(s string) []rune {
	out := []rune{}
	seen := map[rune]struct{}{}
	for _, r := range s {
		if _, ok := seen[r]; !ok {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}
