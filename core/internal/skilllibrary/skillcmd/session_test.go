package skillcmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func createNotes(t *testing.T, b *bench) {
	t.Helper()
	shareWithOperator(t, b)
	b.mustRun(t, alice, "create", "notes", "--owner", "org:"+acme, "--body="+markdown("notes", "library"))
}

func TestTheSessionReasonOfEachKindIsReadThroughTheSessionOption(t *testing.T) {
	cases := []struct {
		reason skilllibrary.Reason
		name   string
	}{
		{skilllibrary.ReasonActive, "active"},
		{skilllibrary.ReasonNotActivated, "not_activated"},
		{skilllibrary.ReasonConditionUnmet, "condition_unmet"},
		{skilllibrary.ReasonUnreadable, "unreadable"},
		{skilllibrary.ReasonNotVisible, "not_visible"},
		{skilllibrary.ReasonConditionUnknown, "condition_unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testSessionReason(t, tc.reason, tc.name)
		})
	}
}

func testSessionReason(t *testing.T, reason skilllibrary.Reason, name string) {
	t.Helper()
	b := newBench(t)
	createNotes(t, b)
	standing := skilllibrary.Standing{Name: "notes", Reason: reason}
	if reason == skilllibrary.ReasonConditionUnknown {
		standing.Cause = errors.New("boom")
	}
	b.sessions.byName["s1"] = skilllibrary.SessionSkills{Standings: []skilllibrary.Standing{
		{Name: "other", Reason: skilllibrary.ReasonActive},
		standing,
	}}
	key, _ := reasonKey(reason)
	want, err := clitext.NewMessages().Text(i18n.English, key, reasonTestParams(reason))
	if err != nil {
		t.Fatal(err)
	}
	if shown := b.mustRun(t, local, "show", "notes", "--session", "s1"); !strings.Contains(shown, want) {
		t.Fatalf("show text = %q, want %q", shown, want)
	}
	if encoded := b.mustRunJSON(t, local, "show", "notes", "--session", "s1"); !strings.Contains(encoded, `"reason":"`+name+`"`) {
		t.Fatalf("show JSON = %s, want reason %s", encoded, name)
	}
	rows := b.rows(t, local, "--session", "s1")
	if !slicesContainsRow(rows, "notes", name) {
		t.Fatalf("list rows = %+v, want notes with reason %s", rows, name)
	}
}

func reasonTestParams(reason skilllibrary.Reason) clitext.Params {
	if reason == skilllibrary.ReasonConditionUnknown {
		return clitext.Params{clitext.ParamReason: "boom"}
	}
	return nil
}

func slicesContainsRow(rows []row, name, reason string) bool {
	return slices.ContainsFunc(rows, func(found row) bool { return found.Name == name && found.Reason == reason })
}

func TestAnUnknownConditionCarriesItsCause(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	b.sessions.byName["s1"] = skilllibrary.SessionSkills{Standings: []skilllibrary.Standing{
		{Name: "notes", Reason: skilllibrary.ReasonConditionUnknown, Cause: errors.New("the session directory is unreadable")},
	}}
	if encoded := b.mustRunJSON(t, local, "show", "notes", "--session", "s1"); !strings.Contains(encoded, `"cause":"the session directory is unreadable"`) {
		t.Fatalf("show JSON = %s, want the cause", encoded)
	}
	if shown := b.mustRun(t, local, "show", "notes", "--session", "s1"); !strings.Contains(shown, "the session directory is unreadable") {
		t.Fatalf("show text = %q, want the cause", shown)
	}
}

func TestTheSessionOptionIsRefusedTheSameWayForExistingAndUnknownSessions(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	b.sessions.byName["s1"] = skilllibrary.SessionSkills{}
	_, existing := b.run(t, alice, "show", "notes", "--session", "s1")
	_, unknown := b.run(t, alice, "show", "notes", "--session", "ghost")
	if existing == nil || unknown == nil {
		t.Fatalf("show for alice with a session: errors %v and %v, want a refusal for both", existing, unknown)
	}
	if existing.Error() != unknown.Error() {
		t.Fatalf("refusal differs: %q for an existing session, %q for an unknown one", existing, unknown)
	}
	if _, listed := b.run(t, alice, "list", "--session", "s1"); listed == nil {
		t.Fatal("list for alice with a session is not refused")
	}
}

func TestAnUnknownSessionIsAnErrorForTheOperator(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	if _, err := b.run(t, local, "show", "notes", "--session", "ghost"); err == nil {
		t.Fatal("show for the operator with an unknown session has no error")
	}
}

func TestAModifiedCopyOfTheSessionIsReportedAndKeptCopiesToo(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	b.sessions.byName["s1"] = skilllibrary.SessionSkills{Edits: []skilllibrary.ProjectionEdit{
		{Name: "notes", Path: "/projection/s1/skills/notes"},
		{Name: "notes-1", Path: "/projection/.kept/s1/notes-1", Kept: true},
	}}
	shown := b.mustRun(t, local, "show", "notes", "--session", "s1")
	if !strings.Contains(shown, "/projection/s1/skills/notes") {
		t.Fatalf("show text = %q, want the modified copy", shown)
	}
	if strings.Contains(shown, "/projection/.kept/s1/notes-1") {
		t.Fatalf("show text = %q, want kept copies only in list", shown)
	}
	rows := b.rows(t, local, "--session", "s1")
	var kept []row
	for _, found := range rows {
		if found.Origin == originKept {
			kept = append(kept, found)
		}
	}
	if len(kept) != 1 || kept[0].Path != "/projection/.kept/s1/notes-1" {
		t.Fatalf("kept rows = %+v, want the kept copy with its path", kept)
	}
	if listed := b.mustRun(t, local, "list", "--session", "s1"); !strings.Contains(listed, "/projection/s1/skills/notes") || !strings.Contains(listed, "/projection/.kept/s1/notes-1") {
		t.Fatalf("list text = %q, want the modified and the kept copy", listed)
	}
}

func TestTheRootsAreNotReadForAnyoneButTheOperator(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	desk := skilllibrary.NewDesk(skilllibrary.Needs{Library: b.library, Circles: b.circles, Uses: b.uses, Agents: agents{"writer"}})
	actor, err := acting(calledBy(t.Context(), alice))
	if err != nil {
		t.Fatal(err)
	}
	read := false
	copies, err := desk.CopiesIn(actor, func() []string {
		read = true
		return []string{t.TempDir()}
	})
	if err != nil {
		t.Fatal(err)
	}
	if read {
		t.Fatal("the roots were read for alice")
	}
	if len(copies.Found) != 0 || len(copies.Roots) != 0 {
		t.Fatalf("copies for alice = %+v, want none", copies)
	}
}

func TestTheListShowsTheUsesOfEverySkillFromOneRead(t *testing.T) {
	b := newBench(t)
	createNotes(t, b)
	b.mustRun(t, alice, "create", "plans", "--owner", "org:"+acme, "--body="+markdown("plans", "library"))
	if err := b.uses.SetSkillDefaultUse(skilllibrary.Activation{Name: "notes"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.uses.SetSkillAgentUse("writer", skilllibrary.Activation{Name: "plans"}, true); err != nil {
		t.Fatal(err)
	}
	rows := b.rows(t, local)
	usesOf := make(map[string]int)
	for _, found := range rows {
		usesOf[found.Name] = len(found.Uses)
	}
	if usesOf["notes"] != 1 || usesOf["plans"] != 1 {
		t.Fatalf("uses per skill = %v, want one use each for notes and plans", usesOf)
	}
	if rows := b.rows(t, alice); len(rows) > 0 && len(rows[0].Uses) != 0 {
		t.Fatalf("list for alice carries uses: %+v", rows)
	}
}
