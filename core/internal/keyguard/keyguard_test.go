package keyguard_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const fixturePkg = "github.com/Herrscherd/herrscher/core/internal/keyguard/testdata/fixture"

const paramsPkg = "github.com/Herrscherd/herrscher/core/internal/keyguard/testdata/params"

func fixtureSources(t *testing.T, dir string) *keyguard.Sources {
	t.Helper()
	sources, err := keyguard.Load(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	return sources
}

func fixtureKey() keyguard.KeyType {
	return keyguard.KeyType{Package: fixturePkg, Name: "messageKey"}
}

func TestKeyViolationsRefuseEachWayOfSpellingAKeyButNotDeclaredKeys(t *testing.T) {
	found, err := fixtureSources(t, "testdata/fixture").KeyViolations(fixtureKey(), nil)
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

func TestKeyViolationsAcceptARuntimeConversionInsideABoundaryOnly(t *testing.T) {
	found, err := fixtureSources(t, "testdata/fixture").KeyViolations(fixtureKey(), []string{fixturePkg + ".fromText"})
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

func TestKeyViolationsRefuseAMissingKeyType(t *testing.T) {
	if _, err := fixtureSources(t, "testdata/fixture").KeyViolations(keyguard.KeyType{Package: fixturePkg, Name: "absent"}, nil); err == nil {
		t.Fatal("KeyViolations with an unknown key type = nil error, want one")
	}
}

func TestParamViolationsRefuseEachMessageGivenOtherParameters(t *testing.T) {
	key := keyguard.KeyType{Package: paramsPkg, Name: "messageKey"}
	found, err := fixtureSources(t, "testdata/params").ParamViolations(key, []string{paramsPkg + ".denial"})
	if err != nil {
		t.Fatal(err)
	}
	wants := map[string]int{
		"msgNamed declares the parameters [Name] and is given []":      3,
		"msgPlain declares the parameters [] and is given [Name]":      1,
		"msgNamed declares the parameters [Name] and is given [Other]": 1,
		"bad.go": 5,
	}
	requireFindings(t, found, wants, 5)
}

func TestParamViolationsCheckALiteralThatNothingCompletes(t *testing.T) {
	key := keyguard.KeyType{Package: paramsPkg, Name: "messageKey"}
	found, err := fixtureSources(t, "testdata/params").ParamViolations(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, found, map[string]int{"good.go": 1}, 6)
}

func requireFindings(t *testing.T, found []string, wants map[string]int, total int) {
	t.Helper()
	if len(found) != total {
		t.Fatalf("%d findings, want %d: %q", len(found), total, found)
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
