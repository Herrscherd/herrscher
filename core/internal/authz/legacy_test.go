package authz

import (
	"slices"
	"testing"
)

func TestLegacyPathsKeepsAFamilyPatternAsItsPrefix(t *testing.T) {
	paths := LegacyPaths()
	for _, want := range [][]string{{"org"}, {"connection"}} {
		if !slices.ContainsFunc(paths, func(path []string) bool { return slices.Equal(path, want) }) {
			t.Fatalf("LegacyPaths lacks the family prefix %v", want)
		}
	}
}
