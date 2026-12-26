package worktreerules_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func TestReleasePatternProtectsEveryBranchBelowIt(t *testing.T) {
	var rules worktreerules.Rules
	for _, branch := range []string{"release/2026/01", "release/2.0/hotfix", "release/3"} {
		if !rules.Forbids(branch) {
			t.Fatalf("Forbids(%q) = false, want release/* to protect every branch below release/", branch)
		}
	}
	if rules.Forbids("release") || rules.Forbids("releases/1") {
		t.Fatal("release/* protects the name release itself or a sibling prefix")
	}
}

func TestTemplateWithoutIssueNorTitleIsRefused(t *testing.T) {
	if _, err := worktreerules.ParseTemplate("{type}/work"); !isInvalid(err) {
		t.Fatalf("ParseTemplate without {issue} nor {titre} = %v, want an invalid value", err)
	}
}

func TestTemplateProposingAForbiddenBranchIsRefusedAtWrite(t *testing.T) {
	if _, err := (worktreerules.Rules{}).Updated(worktreerules.Update{Template: setOf("release/{issue}")}); !isInvalid(err) {
		t.Fatalf("Updated with release/{issue} = %v, want an invalid value", err)
	}
	if _, err := (worktreerules.Rules{}).Updated(worktreerules.Update{Template: setOf("master-{issue}")}); err != nil {
		t.Fatalf("Updated with an allowed template = %v", err)
	}
}

func TestForbiddenUpdateRefusesATemplateThatBecomesForbidden(t *testing.T) {
	current, err := worktreerules.Rules{}.Updated(worktreerules.Update{Template: setOf("feat/{issue}")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := current.Updated(worktreerules.Update{Forbidden: &[]string{"feat/*"}}); !isInvalid(err) {
		t.Fatalf("forbidding the template's branches = %v, want an invalid value", err)
	}
}
