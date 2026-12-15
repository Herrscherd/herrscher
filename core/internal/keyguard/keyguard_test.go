package keyguard_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const fixturePkg = "github.com/Herrscherd/herrscher/core/internal/keyguard/testdata/fixture"

func TestViolationsRefuseLiteralsConversionsAndAliasesButNotDeclaredKeys(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", fixturePkg, "messageKey")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 {
		t.Fatalf("Violations = %d findings, want 3 (misspelled literal, converted literal, local alias): %q", len(found), found)
	}
	for _, finding := range found {
		if !strings.Contains(finding, "bad.go") {
			t.Fatalf("finding outside bad.go: %s", finding)
		}
	}
}

func TestViolationsReportNothingForAPackageWithoutStrayKeys(t *testing.T) {
	found, err := keyguard.Violations("testdata/fixture", fixturePkg, "messageKey")
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range found {
		if strings.Contains(finding, "good.go") {
			t.Fatalf("declared key refused: %s", finding)
		}
	}
}

func TestViolationsRefuseAMissingKeyType(t *testing.T) {
	if _, err := keyguard.Violations("testdata/fixture", fixturePkg, "absent"); err == nil {
		t.Fatal("Violations with an unknown key type = nil error, want one")
	}
}
