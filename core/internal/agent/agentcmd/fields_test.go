package agentcmd_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAgentProfileFieldsAreSetAndReadBack(t *testing.T) {
	opened := deskWithRin(t)
	for field, value := range map[string]string{
		"description": "Relecteur des PR",
		"color":       "#A1B2C3",
		"avatar":      "owl",
		"language":    "fr",
		"tags":        "role:reviewer, team:core",
		"model":       "gum-5.6",
		"host":        knownHost,
		"account":     "perso",
	} {
		opened.set(t, field, value)
	}
	got := opened.shown(t, rin)
	read := []string{got.Description, got.Color, got.Avatar, got.Language, got.Model, got.Host, got.Account}
	if want := []string{"Relecteur des PR", "#A1B2C3", "owl", "fr", "gum-5.6", knownHost, "perso"}; !slices.Equal(read, want) {
		t.Fatalf("profile = %q, want %q", read, want)
	}
	if want := []string{"role:reviewer", "team:core"}; !slices.Equal(got.Tags, want) {
		t.Fatalf("tags = %q, want %q", got.Tags, want)
	}
}

func TestAgentSetColorRefusesANonHexValueAndKeepsThePreviousOne(t *testing.T) {
	opened := deskWithRin(t)
	opened.set(t, "color", "#112233")
	requireKey(t, opened.refusesToSet(t, "color", "red"), clitext.HostErrAgentValue)
	if got := opened.shown(t, rin).Color; got != "#112233" {
		t.Fatalf("color = %q, want the previous #112233", got)
	}
}

func TestAgentSetHostRefusesAnUnknownHost(t *testing.T) {
	opened := deskWithRin(t)
	requireKey(t, opened.refusesToSet(t, "host", "vps-9"), clitext.HostErrNoHostRegistered)
	if got := opened.shown(t, rin).Host; got != "" {
		t.Fatalf("host after a refusal = %q, want none", got)
	}
}

func TestAgentFallbackModelIsStoredWithTheVendorThatServesIt(t *testing.T) {
	opened := deskWithRin(t)
	opened.set(t, "fallback", cedarModel)
	opened.requireFallback(t, "cedar", cedarModel, "inherit")
}

func TestAgentFallbackModelUnknownToEveryVendorIsRefused(t *testing.T) {
	opened := deskWithRin(t)
	if err := opened.refusesToSet(t, "fallback", "gw-nowhere-9"); !errors.Is(err, errUnknownModel) {
		t.Fatalf("err = %v, want the reason of the refusal", err)
	}
	opened.requireFallback(t, "", "", "inherit")
}

func TestAgentFallbackWordsClearTheModelAndItsVendor(t *testing.T) {
	for _, word := range []string{"off", "inherit"} {
		t.Run(word, func(t *testing.T) {
			opened := deskWithRin(t)
			opened.set(t, "fallback", cedarModel)
			opened.set(t, "fallback", word)
			opened.requireFallback(t, "", "", word)
		})
	}
}

func TestAgentFallbackOnFollowsTheAccounts(t *testing.T) {
	opened := deskWithRin(t)
	opened.set(t, "fallback", "on")
	opened.requireFallback(t, "", "", "on")
}

func TestAgentBudgetsWriteOnlyTheGivenLimits(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-memory-budget", "--name", rin, "--skills-menu", "300", "--skills-expansion", "2000")
	opened.must(t, "agent", "set-memory-budget", "--name", rin, "--memory-recall", "500")
	opened.must(t, "agent", "set-budget", "--name", rin, "--session-cost", "3")
	got := opened.shown(t, rin)
	if got.MemoryBudget.RecallTokens != 500 || got.SkillsBudget.MenuTokens != 300 || got.SkillsBudget.ExpansionTokens != 2000 || got.SessionCost != 3 {
		t.Fatalf("budgets = memory %+v skills %+v cost %v, want 500, 300, 2000 and 3", got.MemoryBudget, got.SkillsBudget, got.SessionCost)
	}
}

func TestAgentBudgetWritesNothingWhenOneLimitIsRefused(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-memory-budget", "--name", rin, "--memory-recall", "900")
	requireKey(t, opened.refused(t, "agent", "set-memory-budget", "--name", rin, "--memory-recall", "500", "--skills-menu", "many"), clitext.HostErrAgentValue)
	if got := opened.shown(t, rin).MemoryBudget.RecallTokens; got != 900 {
		t.Fatalf("memory recall after a refusal = %d, want 900 untouched", got)
	}
}

func TestAgentBudgetsRefuseANegativeLimit(t *testing.T) {
	opened := deskWithRin(t)
	requireKey(t, opened.refused(t, "agent", "set-memory-budget", "--name", rin, "--memory-recall=-1"), clitext.HostErrAgentValue)
	requireKey(t, opened.refused(t, "agent", "set-budget", "--name", rin, "--session-cost=-1"), clitext.HostErrAgentValue)
}

func (d *desk) requireFallback(t *testing.T, vendor, model, account string) {
	t.Helper()
	got := d.shown(t, rin)
	if got.FallbackVendor != vendor || got.FallbackModel != model || got.AccountFallback != account {
		t.Fatalf("fallback = %q on %q, accounts %q; want %q on %q, accounts %q", got.FallbackModel, got.FallbackVendor, got.AccountFallback, model, vendor, account)
	}
}
