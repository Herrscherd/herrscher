package keyguard_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const fixturePkg = "github.com/Herrscherd/herrscher/core/internal/keyguard/testdata/fixture"

func TestViolationsRefuseLiteralsConversionsAndAliasesButNotDeclaredKeys(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", ".", fixturePkg, "messageKey")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 5 {
		t.Fatalf("Violations = %d findings, want 5 (misspelled literal, converted literal, local alias, runtime conversions in bad.go and boundary.go): %q", len(found), found)
	}
	for _, finding := range found {
		if strings.Contains(finding, "good.go") || strings.Contains(finding, "keys_fixture.go") {
			t.Fatalf("declared key refused: %s", finding)
		}
	}
}

func TestViolationsAcceptARuntimeConversionInsideABoundary(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", ".", fixturePkg, "messageKey", fixturePkg+".fromText")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 4 {
		t.Fatalf("Violations = %d findings, want 4 once fromText is a boundary: %q", len(found), found)
	}
	for _, finding := range found {
		if strings.Contains(finding, "boundary.go") {
			t.Fatalf("boundary conversion refused: %s", finding)
		}
	}
}

func TestViolationsRefuseAMissingKeyType(t *testing.T) {
	if _, err := keyguard.Violations("testdata/fixture", ".", fixturePkg, "absent"); err == nil {
		t.Fatal("Violations with an unknown key type = nil error, want one")
	}
}
