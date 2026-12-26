package skillcmd

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/skills"
)

func (b *bench) openedAt(skill string, ago time.Duration, agent, session, project string) {
	b.openings = append(b.openings, skillopening.Opening{
		Time: b.now.Add(-ago), Skill: skill, Version: 1, Agent: agent, Session: session, Project: project, Turn: "t",
	})
}

func (b *bench) usageOf(t *testing.T, principal string, args ...string) usageReport {
	t.Helper()
	var report usageReport
	b.decode(t, &report, principal, "usage", args...)
	return report
}

func usageRowNamed(t *testing.T, report usageReport, name string) usageRow {
	t.Helper()
	for index := range report.Skills {
		if report.Skills[index].Name == name {
			return report.Skills[index]
		}
	}
	t.Fatalf("usage has no row for %q: %+v", name, report.Skills)
	return usageRow{}
}

func TestUsageCountsTheOpeningsOfTheWindowAndShowsANeverOpenedSkillAsZero(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "write things down"))
	b.mustRun(t, local, "create", "idle", "--body="+markdown("idle", "not read"))
	b.openedAt("notes", 1*24*time.Hour, "writer", "s1", "")
	b.openedAt("notes", 3*24*time.Hour, "writer", "s1", "")
	b.openedAt("notes", 10*24*time.Hour, "writer", "s1", "")

	report := b.usageOf(t, local)
	notes := usageRowNamed(t, report, "notes")
	if notes.Openings != 2 || !notes.Last.Equal(b.now.Add(-24*time.Hour)) {
		t.Fatalf("notes = %+v, want 2 openings in 7 days with the last one a day ago", notes)
	}
	idle := usageRowNamed(t, report, "idle")
	if idle.Openings != 0 || !idle.Last.IsZero() || *idle.Menu == 0 {
		t.Fatalf("idle = %+v, want zero openings and a menu weight", idle)
	}
	if *notes.Menu != skills.MenuTokens("notes", "a test skill") {
		t.Fatalf("notes menu = %d, want the menu tokens of its line", *notes.Menu)
	}
}

func TestUsageDaysDefaultToSevenAndAreBounded(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.openedAt("notes", 9*24*time.Hour, "", "s1", "")
	if report := b.usageOf(t, local); report.Days != 7 || usageRowNamed(t, report, "notes").Openings != 0 {
		t.Fatalf("default usage = %+v, want 7 days without the opening of 9 days ago", report)
	}
	if report := b.usageOf(t, local, "--days", "10"); usageRowNamed(t, report, "notes").Openings != 1 {
		t.Fatalf("usage --days 10 = %+v, want the opening of 9 days ago", report)
	}
	for _, days := range []string{"0", "121", "abc", "-3"} {
		if _, err := b.run(t, local, "usage", "--days", days); err == nil {
			t.Fatalf("usage --days %s was accepted", days)
		}
	}
	if _, err := b.run(t, local, "usage", "--days", "120"); err != nil {
		t.Fatalf("usage --days 120 refused: %v", err)
	}
}

func TestUsageLocalOperatorSeesAgentsSessionsAndProjects(t *testing.T) {
	b := newBench(t)
	b.project(t, "atlas", circle{writers: []string{aliceOwner}})
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.openedAt("notes", time.Hour, "writer", "s1", "atlas")
	b.openedAt("notes", 2*time.Hour, "", "s2", "")

	row := usageRowNamed(t, b.usageOf(t, local), "notes")
	if len(row.Agents) != 2 || row.Agents[0] != (tally{Key: "", Count: 1}) || row.Agents[1] != (tally{Key: "writer", Count: 1}) {
		t.Fatalf("agents = %+v", row.Agents)
	}
	if len(row.Sessions) != 2 || len(row.Projects) != 2 {
		t.Fatalf("sessions = %+v, projects = %+v", row.Sessions, row.Projects)
	}
}

func TestUsageLinkedPersonSeesOnlyTotalsOfTheSkillsHeCanRead(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}, readers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "team", "--owner", "org:"+acme, "--body="+markdown("team", "shared"))
	b.mustRun(t, alice, "create", "private", "--body="+markdown("private", "mine"))
	b.openedAt("team", time.Hour, "writer", "leadsession", "atlas")

	text, err := b.run(t, bob, "usage")
	if err != nil {
		t.Fatal(err)
	}
	report := b.usageOf(t, bob)
	if len(report.Skills) != 1 || report.Skills[0].Name != "team" || report.Skills[0].Openings != 1 {
		t.Fatalf("bob sees %+v, want the team skill only with its one opening", report.Skills)
	}
	if report.Skills[0].Agents != nil || report.Skills[0].Sessions != nil || report.Skills[0].Projects != nil || report.Weights != nil {
		t.Fatalf("bob sees the breakdown %+v", report)
	}
	for _, hidden := range []string{"writer", "leadsession", "atlas"} {
		if strings.Contains(text, hidden) {
			t.Fatalf("bob's usage names %q: %s", hidden, text)
		}
	}
}

func TestUsageOfAnInvisibleSkillAnswersLikeAnUnknownOne(t *testing.T) {
	b := newBench(t)
	b.project(t, "atlas", circle{writers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "plan", "--owner", "project:atlas", "--body="+markdown("plan", "one"))
	_, hidden := b.run(t, bob, "usage", "plan")
	_, missing := b.run(t, bob, "usage", "ghost")
	if hidden == nil || missing == nil || strings.ReplaceAll(hidden.Error(), "plan", "ghost") != missing.Error() {
		t.Fatalf("hidden = %v, unknown = %v: they must answer alike", hidden, missing)
	}
}

func TestUsageWeightOfAnAgentIsItsSetCappedByItsMenuBudget(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.mustRun(t, local, "create", "idle", "--body="+markdown("idle", "y"))
	b.mustRun(t, local, "create", "other", "--body="+markdown("other", "z"))
	b.uses.byAgent["writer"] = map[string]skilllibrary.Activation{"notes": {Name: "notes"}, "idle": {Name: "idle"}}
	b.uses.byDefault["other"] = skilllibrary.Activation{Name: "other"}
	sum := skills.MenuTokens("notes", "a test skill") + skills.MenuTokens("idle", "a test skill")

	weights := b.usageOf(t, local).Weights
	if len(weights) != 2 || weights[0].Agent != "" || weights[0].Menu != skills.MenuTokens("other", "a test skill") {
		t.Fatalf("weights = %+v, want the default set alone without a cap first", weights)
	}
	if weights[1].Agent != "writer" || weights[1].Menu != sum || weights[1].Budget != 0 {
		t.Fatalf("writer weight = %+v, want the sum %d without a budget", weights[1], sum)
	}

	b.budgets["writer"] = skills.Budget{Menu: 10}
	if capped := b.usageOf(t, local).Weights[1]; capped.Menu != 10 || capped.Budget != 10 {
		t.Fatalf("capped writer weight = %+v, want 10 under a budget of 10", capped)
	}
}

func TestShowGivesTheMenuAndOpeningWeightsOfTheSkill(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "write things down"))
	var view skillView
	b.decode(t, &view, local, "show", "notes")
	if view.Menu != skills.MenuTokens("notes", "a test skill") {
		t.Fatalf("show menu = %d", view.Menu)
	}
	if view.Open != skills.BodyTokens("write things down") {
		t.Fatalf("show open = %d, want the tokens of the body", view.Open)
	}
	encoded, err := json.Marshal(view)
	if err != nil || !strings.Contains(string(encoded), `"menuTokens"`) || !strings.Contains(string(encoded), `"openTokens"`) {
		t.Fatalf("show JSON = %s, %v", encoded, err)
	}
}

func (b *bench) loseBody(t *testing.T, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(b.root, name, "versions", "1", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func weightNamed(t *testing.T, weights []agentWeight, agent string) agentWeight {
	t.Helper()
	at := slices.IndexFunc(weights, func(weight agentWeight) bool { return weight.Agent == agent })
	if at < 0 {
		t.Fatalf("weights %+v have no line for %q", weights, agent)
	}
	return weights[at]
}

func TestUsageMarksASkillWhoseBodyIsUnreadableInsteadOfZeros(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "broken", "--body="+markdown("broken", "one"))
	b.mustRun(t, local, "create", "fine", "--body="+markdown("fine", "two"))
	b.loseBody(t, "broken")
	report := b.usageOf(t, local)
	if broken := usageRowNamed(t, report, "broken"); !broken.Unreadable || broken.Menu != nil || broken.Open != nil {
		t.Fatalf("broken = %+v, want unreadable with no numbers", broken)
	}
	if fine := usageRowNamed(t, report, "fine"); fine.Unreadable || fine.Menu == nil || fine.Open == nil {
		t.Fatalf("fine = %+v, want its numbers", fine)
	}
	text, err := b.run(t, local, "usage", "broken")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "unreadable") {
		t.Fatalf("usage broken = %q, want it marked unreadable", text)
	}
}

func TestUsageNamesTheDaysItCouldNotCountForEveryReader(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}, readers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "team", "--owner", "org:"+acme, "--body="+markdown("team", "shared"))
	b.unreadableDays = []string{"2026-12-20.jsonl"}
	want := []string{"2026-12-20"}
	if report := b.usageOf(t, local); !slices.Equal(report.UnreadableDays, want) {
		t.Fatalf("operator usage days = %v, want %v", report.UnreadableDays, want)
	}
	if report := b.usageOf(t, bob); !slices.Equal(report.UnreadableDays, want) {
		t.Fatalf("linked usage days = %v, want %v", report.UnreadableDays, want)
	}
	text, err := b.run(t, bob, "usage")
	if err != nil || !strings.Contains(text, "2026-12-20") || strings.Contains(text, ".jsonl") {
		t.Fatalf("linked usage text = %q, %v: want the bare date of the day not counted", text, err)
	}
}

func TestUsageABrokenBudgetAffectsOnlyItsAgentsLine(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.uses.byAgent["writer"] = map[string]skilllibrary.Activation{"notes": {Name: "notes"}}
	b.uses.byAgent["reader"] = map[string]skilllibrary.Activation{"notes": {Name: "notes"}}
	b.budgetErrs["writer"] = errors.New("budget file broken")
	weights := b.usageOf(t, local).Weights
	sum := skills.MenuTokens("notes", "a test skill")
	if writer := weightNamed(t, weights, "writer"); !writer.BudgetUnreadable || writer.Menu != sum || writer.Budget != 0 {
		t.Fatalf("writer = %+v, want its uncapped sum flagged with an unreadable budget", writer)
	}
	if reader := weightNamed(t, weights, "reader"); reader.BudgetUnreadable || reader.Menu != sum {
		t.Fatalf("reader = %+v, want its line whole beside the broken budget", reader)
	}
}

func TestUsageGivesADeletedAgentsSetItsWeightUncapped(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.uses.byAgent["gone"] = map[string]skilllibrary.Activation{"notes": {Name: "notes"}}
	gone := weightNamed(t, b.usageOf(t, local).Weights, "gone")
	if gone.Menu != skills.MenuTokens("notes", "a test skill") || gone.Budget != 0 || gone.BudgetUnreadable {
		t.Fatalf("deleted agent = %+v, want its set uncapped with no budget", gone)
	}
}

func TestUsageFlagsASetWhoseSkillIsMissingFromTheLibrary(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.uses.byDefault["notes"] = skilllibrary.Activation{Name: "notes"}
	b.uses.byDefault["ghost"] = skilllibrary.Activation{Name: "ghost"}
	weights := b.usageOf(t, local).Weights
	if !weights[0].Incomplete || weights[0].Menu != skills.MenuTokens("notes", "a test skill") {
		t.Fatalf("default weight = %+v, want the readable skill counted and the total flagged incomplete", weights[0])
	}
	text, err := b.run(t, local, "usage")
	if err != nil || !strings.Contains(text, "incomplete") {
		t.Fatalf("usage text = %q, %v: want the incomplete total said", text, err)
	}
}

func TestUsageOfOneSkillCarriesNoWeights(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "x"))
	b.uses.byAgent["writer"] = map[string]skilllibrary.Activation{"notes": {Name: "notes"}}
	if report := b.usageOf(t, local, "notes"); report.Weights != nil {
		t.Fatalf("usage notes weights = %+v, want none: weights belong to the full list", report.Weights)
	}
}
