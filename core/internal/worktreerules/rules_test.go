package worktreerules_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func setOf(value string) *string {
	return &value
}

func TestTemplateRefusesAnUnknownPlaceholder(t *testing.T) {
	if _, err := worktreerules.ParseTemplate("{type}/{issue}-{title}"); !isInvalid(err) {
		t.Fatalf("ParseTemplate with an unknown placeholder = %v, want an invalid value", err)
	}
}

func TestTemplateRefusesATextThatIsNoBranchName(t *testing.T) {
	if _, err := worktreerules.ParseTemplate("{type}/{issue}..{titre}"); !isInvalid(err) {
		t.Fatalf("ParseTemplate of a branch name with .. = %v, want an invalid value", err)
	}
}

func TestTemplateRendersWithoutTitleLeavingNoDash(t *testing.T) {
	template, err := worktreerules.ParseTemplate(worktreerules.DefaultTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if got := template.Render(worktreerules.Values{Type: "feat", Issue: "12"}); got != "feat/12" {
		t.Fatalf("Render without a title = %q, want feat/12", got)
	}
	if got := template.Render(worktreerules.Values{Type: "fix", Issue: "12", Title: "boom"}); got != "fix/12-boom" {
		t.Fatalf("Render with a title = %q, want fix/12-boom", got)
	}
}

func TestUnsetRulesAnswerTheirDefaults(t *testing.T) {
	var rules worktreerules.Rules
	if !rules.IsZero() || rules.BaseRule() != worktreerules.BaseOrigin || rules.AfterMergeRule() != worktreerules.AfterMergeKeep || rules.PushRule() != worktreerules.PushManual {
		t.Fatalf("zero Rules = %+v, want every default", rules.Entries())
	}
	for _, entry := range rules.Entries() {
		if !entry.Default {
			t.Fatalf("entry %s is not marked as its default", entry.Rule)
		}
	}
}

func TestResetWordRestoresTheDefaultOfARule(t *testing.T) {
	rules, err := worktreerules.Rules{}.Updated(worktreerules.Update{Base: setOf(worktreerules.BaseHead)})
	if err != nil {
		t.Fatal(err)
	}
	rules, err = rules.Updated(worktreerules.Update{Base: setOf(worktreerules.ResetWord)})
	if err != nil {
		t.Fatal(err)
	}
	if !rules.IsZero() {
		t.Fatalf("rules after reset = %+v, want the defaults", rules.Entries())
	}
}

func TestAnInvalidValueRefusesTheWholeUpdate(t *testing.T) {
	_, err := worktreerules.Rules{}.Updated(worktreerules.Update{Base: setOf(worktreerules.BaseHead), Push: setOf("sometimes")})
	if !isInvalid(err) {
		t.Fatalf("Updated with an unknown push = %v, want an invalid value", err)
	}
}

func TestForbidsRefusesTheDefaultBranchAndTheDefaultPatterns(t *testing.T) {
	var rules worktreerules.Rules
	for _, branch := range []string{"master", "release/2.0"} {
		if !rules.Forbids(branch, "") {
			t.Fatalf("Forbids(%q) = false, want the default patterns to forbid it", branch)
		}
	}
	if rules.Forbids("feat/12", "") {
		t.Fatal("Forbids(feat/12) = true, want an agent branch to be allowed")
	}
	if !rules.Forbids("trunk", "trunk") {
		t.Fatal("Forbids of the default branch of the repository = false")
	}
	if rules.Forbids("", "") {
		t.Fatal("Forbids of no branch = true")
	}
}

func TestForbiddenPatternsReplaceTheDefaultsWhenSet(t *testing.T) {
	rules, err := worktreerules.Rules{}.Updated(worktreerules.Update{Forbidden: &[]string{"main"}})
	if err != nil {
		t.Fatal(err)
	}
	if rules.Forbids("master", "") || !rules.Forbids("main", "") {
		t.Fatalf("forbidden = %v, want only main", rules.Forbidden())
	}
}

func TestAMalformedPatternIsRefused(t *testing.T) {
	if _, err := (worktreerules.Rules{}).Updated(worktreerules.Update{Forbidden: &[]string{"release/["}}); !isInvalid(err) {
		t.Fatalf("Updated with a malformed pattern = %v, want an invalid value", err)
	}
}

func TestRulesRoundTripThroughJSONWithOnlyTheSetValues(t *testing.T) {
	rules, err := worktreerules.Rules{}.Updated(worktreerules.Update{AfterMerge: setOf(worktreerules.AfterMergeDelete)})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"after_merge":"delete"}` {
		t.Fatalf("JSON = %s, want only after_merge", encoded)
	}
	var back worktreerules.Rules
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	if back.AfterMergeRule() != worktreerules.AfterMergeDelete {
		t.Fatalf("after-merge read back = %q", back.AfterMergeRule())
	}
}

func isInvalid(err error) bool {
	var invalid *worktreerules.InvalidError
	return errors.As(err, &invalid)
}
