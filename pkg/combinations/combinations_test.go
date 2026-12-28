package combinations

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestGenerateDomainCombinations(t *testing.T) {
	tests := []struct {
		name       string
		characters string
		patterns   []string
		tlds       []string
		want       []string
	}{
		{"wildcards", "ab", []string{"x__"}, []string{"com"}, []string{"xaa.com", "xab.com", "xba.com", "xbb.com"}},
		{"no wildcard", "ab", []string{"hello"}, []string{"com"}, []string{"hello.com"}},
		{"interleaves tlds", "ab", []string{"_"}, []string{"com", "se"}, []string{"a.com", "a.se", "b.com", "b.se"}},
		{"removes duplicates", "aa", []string{"x_", "x_", "xa"}, []string{"com", "com"}, []string{"xa.com"}},
		{"skips outer hyphens", "a-", []string{"_b_"}, []string{"com"}, []string{"aba.com"}},
		{"keeps inner hyphens", "a-", []string{"b_b"}, []string{"com"}, []string{"bab.com", "b-b.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GenerateDomainCombinations(tt.characters, tt.patterns, tt.tlds)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestCount(t *testing.T) {
	if got := Count("aoe", []string{"h_ll_", "w_rld"}, []string{"se", "nu"}); got != 24 {
		t.Errorf("Expected 24, got %v", got)
	}
	if got := Count("abcdefghij", []string{strings.Repeat("_", 63)}, []string{"com"}); got != math.MaxInt {
		t.Errorf("Expected overflow to be capped, got %v", got)
	}
}
