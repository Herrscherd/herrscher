package keyguard_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const fixturePkg = "github.com/Herrscherd/herrscher/core/internal/keyguard/testdata/fixture"

func fixtureKeyTypes() []keyguard.KeyType {
	return []keyguard.KeyType{{Package: fixturePkg, Name: "messageKey"}}
}

func TestViolationsRefuseEachWayOfSpellingAKeyButNotDeclaredKeys(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", ".", fixtureKeyTypes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	wants := map[string]int{
		"is not a declared key":              2,
		"spells a declared key":              1,
		"constant that no keys file":         3,
		"builds a key from a runtime string": 2,
	}
	requireFindings(t, found, wants, 8)
	for _, finding := range found {
		if strings.Contains(finding, "good.go") || strings.Contains(finding, "keys_fixture.go") {
			t.Fatalf("declared key refused: %s", finding)
		}
	}
}

func TestViolationsAcceptARuntimeConversionInsideABoundaryOnly(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", ".", fixtureKeyTypes(), []string{fixturePkg + ".fromText"})
	if err != nil {
		t.Fatal(err)
	}
	wants := map[string]int{
		"is not a declared key":              2,
		"spells a declared key":              1,
		"constant that no keys file":         3,
		"builds a key from a runtime string": 1,
	}
	requireFindings(t, found, wants, 7)
	for _, finding := range found {
		if strings.Contains(finding, "boundary.go") && strings.Contains(finding, "runtime string") {
			t.Fatalf("boundary conversion refused: %s", finding)
		}
	}
}

func TestViolationsRefuseAMissingKeyType(t *testing.T) {
	if _, err := keyguard.Violations("testdata/fixture", ".", []keyguard.KeyType{{Package: fixturePkg, Name: "absent"}}, nil); err == nil {
		t.Fatal("Violations with an unknown key type = nil error, want one")
	}
}

func requireFindings(t *testing.T, found []string, wants map[string]int, total int) {
	t.Helper()
	if len(found) != total {
		t.Fatalf("Violations = %d findings, want %d: %q", len(found), total, found)
	}
	for fragment, want := range wants {
		got := 0
		for _, finding := range found {
			if strings.Contains(finding, fragment) {
				got++
			}
		}
		if got != want {
			t.Fatalf("findings containing %q = %d, want %d: %q", fragment, got, want, found)
		}
	}
}
