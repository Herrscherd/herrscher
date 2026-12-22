package authz

import (
	"slices"
	"testing"
)

func TestLegacyPathsKeepsAnExactVerbAsItsPath(t *testing.T) {
	if !slices.ContainsFunc(LegacyPaths(), func(path []string) bool { return slices.Equal(path, []string{"memory", "restore"}) }) {
		t.Fatal("LegacyPaths lacks the exact verb memory restore")
	}
}
