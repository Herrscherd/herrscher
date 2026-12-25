package skillcmd

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

func TestShowDecodesAsASkillView(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "write things down"))
	var view skillView
	b.decode(t, &view, alice, "show", "notes")
	if view.Name != "notes" || view.Version != 1 || view.Description != "a test skill" || !strings.Contains(view.Body, "write things down") {
		t.Fatalf("show view = %+v", view)
	}
	if !strings.Contains(view.Owner, aliceOwner) || view.At.IsZero() || view.Digest == "" || view.Author != aliceOwner {
		t.Fatalf("show view owner and dating = %+v", view)
	}
	if view.Files == nil || len(view.Files) != 0 {
		t.Fatalf("show view files = %#v, want an empty non-nil list", view.Files)
	}
}

func TestVersionsDecodeAsVersionViews(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "edit", "notes", "--body="+markdown("notes", "two"), "--expect", "1")
	var versions []versionView
	b.decode(t, &versions, alice, "versions", "notes")
	if len(versions) != 2 || versions[0].Number != 2 || versions[1].Number != 1 {
		t.Fatalf("versions = %+v, want versions 2 and 1, newest first", versions)
	}
	if versions[0].Author != aliceOwner || versions[0].At.IsZero() || versions[0].Digest == "" {
		t.Fatalf("version 2 = %+v", versions[0])
	}
}

func TestCreateDecodesAsAWriteViewWithItsFindings(t *testing.T) {
	b := newBench(t)
	var created writeView
	b.decode(t, &created, alice, "create", "notes", "--body="+markdown("notes", "see https://example.com/docs"))
	if created.Name != "notes" || created.Version != 1 || !strings.Contains(created.Owner, aliceOwner) {
		t.Fatalf("create view = %+v", created)
	}
	if len(created.Findings) != 1 {
		t.Fatalf("create findings = %+v, want one link finding", created.Findings)
	}
	finding := created.Findings[0]
	if finding.Kind != skills.Link.String() || finding.File != skilllibrary.MarkdownFile || finding.Line != 5 {
		t.Fatalf("create finding = %+v", finding)
	}
}

func TestCreateWithoutFindingsDecodesAnEmptyList(t *testing.T) {
	b := newBench(t)
	var created writeView
	b.decode(t, &created, alice, "create", "notes", "--body="+markdown("notes", "plain"))
	if created.Findings == nil || len(created.Findings) != 0 {
		t.Fatalf("create findings = %#v, want an empty non-nil list", created.Findings)
	}
}

func TestEditDecodesAsAWriteView(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	var edited writeView
	b.decode(t, &edited, alice, "edit", "notes", "--body="+markdown("notes", "two"), "--expect", "1")
	if edited.Name != "notes" || edited.Version != 2 || !strings.Contains(edited.Owner, aliceOwner) {
		t.Fatalf("edit view = %+v", edited)
	}
}

func TestRevertDecodesAsAWriteView(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "edit", "notes", "--body="+markdown("notes", "two"))
	var reverted writeView
	b.decode(t, &reverted, alice, "revert", "notes", "--to", "1")
	if reverted.Name != "notes" || reverted.Version != 3 || !strings.Contains(reverted.Owner, aliceOwner) {
		t.Fatalf("revert view = %+v", reverted)
	}
}

func TestShareDecodesAsAWriteView(t *testing.T) {
	b := newBench(t)
	b.project(t, "atlas", circle{writers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	var shared writeView
	b.decode(t, &shared, alice, "share", "notes", "--owner", "project:atlas")
	if shared.Name != "notes" || shared.Version != 1 || !strings.Contains(shared.Owner, "atlas") || len(shared.Findings) != 0 {
		t.Fatalf("share view = %+v", shared)
	}
}

func TestAProjectTheCallerCannotSeeAnswersLikeAnUnknownOne(t *testing.T) {
	b := newBench(t)
	b.project(t, "atlas", circle{writers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "plan", "--owner", "project:atlas", "--body="+markdown("plan", "one"))
	_, hidden := b.run(t, bob, "show", "plan")
	_, missing := b.run(t, bob, "show", "ghost")
	if hidden == nil || missing == nil || strings.ReplaceAll(hidden.Error(), "plan", "ghost") != missing.Error() {
		t.Fatalf("hidden skill = %v, unknown skill = %v: they must answer alike", hidden, missing)
	}
	_, hiddenOwner := b.run(t, bob, "create", "other", "--owner", "project:atlas", "--body="+markdown("other", "x"))
	_, missingOwner := b.run(t, bob, "create", "other", "--owner", "project:ghost", "--body="+markdown("other", "x"))
	if hiddenOwner == nil || missingOwner == nil || strings.ReplaceAll(hiddenOwner.Error(), "atlas", "ghost") != missingOwner.Error() {
		t.Fatalf("hidden project owner = %v, unknown project owner = %v: they must answer alike", hiddenOwner, missingOwner)
	}
	if lists(b.rows(t, bob), "plan") {
		t.Fatal("a non-member lists a skill of a project with members")
	}
}

func TestAnUnreadableSkillAnswersAMemberLikeAnUnknownOneButTheOperatorSeesTheCause(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "broken", "--body="+markdown("broken", "x"))
	b.corruptRecord(t, "broken")
	_, unreadable := b.run(t, bob, "show", "broken")
	_, missing := b.run(t, bob, "show", "ghost")
	if unreadable == nil || missing == nil || strings.ReplaceAll(unreadable.Error(), "broken", "ghost") != missing.Error() {
		t.Fatalf("unreadable skill = %v, unknown skill = %v: they must answer alike", unreadable, missing)
	}
	_, operator := b.run(t, local, "show", "broken")
	if operator == nil || operator.Error() == missing.Error() {
		t.Fatalf("the operator sees %v, want the cause of the unreadable record", operator)
	}
}

func TestTheSkillListGivesLibraryRowsTheirDescriptionAndScope(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "team", "--owner", "org:"+acme, "--body="+markdown("team", "shared"))
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	rows := b.rows(t, alice)
	team := rowNamed(t, rows, "team")
	if team.Scope != scopeOrg || team.Description != "a test skill" || team.MenuTokens == 0 {
		t.Fatalf("org row = %+v", team)
	}
	if notes := rowNamed(t, rows, "notes"); notes.Scope != scopeUser || notes.Description != "a test skill" {
		t.Fatalf("person row = %+v", notes)
	}
}

func TestTheSkillListLimitNeverCutsLibraryRows(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "one", "--body="+markdown("one", "x"))
	b.mustRun(t, alice, "create", "two", "--body="+markdown("two", "y"))
	rows := b.rows(t, alice, "--limit", "1")
	rowNamed(t, rows, "one")
	rowNamed(t, rows, "two")
}
