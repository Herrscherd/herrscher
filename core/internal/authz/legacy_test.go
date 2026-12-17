package authz

import (
	"slices"
	"testing"
)

func TestLegacyPathsKeepsAFamilyPatternAsItsPrefix(t *testing.T) {
	paths := LegacyPaths()
	for _, want := range [][]string{{"role"}, {"device"}, {"ui", "prefs"}} {
		if !slices.ContainsFunc(paths, func(path []string) bool { return slices.Equal(path, want) }) {
			t.Fatalf("LegacyPaths lacks the family prefix %v", want)
		}
	}
}

func TestLegacyPathsKeepsAnExactVerbAsItsPath(t *testing.T) {
	if !slices.ContainsFunc(LegacyPaths(), func(path []string) bool { return slices.Equal(path, []string{"approve", "allow"}) }) {
		t.Fatal("LegacyPaths lacks the exact verb approve allow")
	}
}
