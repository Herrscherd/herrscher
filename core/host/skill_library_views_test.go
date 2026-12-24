package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

func skillTestProject(t *testing.T, st *state.State, name string, members map[string]projects.Role) {
	t.Helper()
	if err := st.AddProject(projects.Project{Name: name}); err != nil {
		t.Fatal(err)
	}
	for person, role := range members {
		if err := st.AddProjectMember(name, person, role, skillTestLocal(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func skillTestRowNamed(t *testing.T, rows []skillRow, name string) skillRow {
	t.Helper()
	for index := range rows {
		if rows[index].Name == name {
			return rows[index]
		}
	}
	t.Fatalf("the skill list %+v has no row named %q", rows, name)
	return skillRow{}
}

func TestShowDecodesAsASkillView(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "write things down"))
	var view skillView
	skillTestDecode(t, h, &view, "skill", "show", "notes")
	if view.Name != "notes" || view.Version != 1 || view.Description != "a test skill" || !strings.Contains(view.Body, "write things down") {
		t.Fatalf("show view = %+v", view)
	}
	if !strings.Contains(view.Owner, skillTestAliceOwner) || view.At.IsZero() || view.Digest == "" || view.Author != skillTestAliceOwner {
		t.Fatalf("show view owner and dating = %+v", view)
	}
	if view.Files == nil || len(view.Files) != 0 {
		t.Fatalf("show view files = %#v, want an empty non-nil list", view.Files)
	}
}

func TestVersionsDecodeAsVersionViews(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "1")
	var versions []versionView
	skillTestDecode(t, h, &versions, "skill", "versions", "notes")
	if len(versions) != 2 || versions[0].Number != 2 || versions[1].Number != 1 {
		t.Fatalf("versions = %+v, want versions 2 and 1, newest first", versions)
	}
	if versions[0].Author != skillTestAliceOwner || versions[0].At.IsZero() || versions[0].Digest == "" {
		t.Fatalf("version 2 = %+v", versions[0])
	}
}

func TestCreateDecodesAsAWriteViewWithItsFindings(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	var created skillWriteView
	skillTestDecode(t, h, &created, "skill", "create", "notes", "--body="+skillTestBody("notes", "see https://example.com/docs"))
	if created.Name != "notes" || created.Version != 1 || !strings.Contains(created.Owner, skillTestAliceOwner) {
		t.Fatalf("create view = %+v", created)
	}
	if len(created.Findings) != 1 {
		t.Fatalf("create findings = %+v, want one link finding", created.Findings)
	}
	finding := created.Findings[0]
	if finding.Kind != skills.Link.String() || finding.File != skillMarkdownFile || finding.Line != 5 {
		t.Fatalf("create finding = %+v", finding)
	}
}

func TestCreateWithoutFindingsDecodesAnEmptyList(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	var created skillWriteView
	skillTestDecode(t, h, &created, "skill", "create", "notes", "--body="+skillTestBody("notes", "plain"))
	if created.Findings == nil || len(created.Findings) != 0 {
		t.Fatalf("create findings = %#v, want an empty non-nil list", created.Findings)
	}
}

func TestEditDecodesAsAWriteView(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	var edited skillWriteView
	skillTestDecode(t, h, &edited, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "1")
	if edited.Name != "notes" || edited.Version != 2 || !strings.Contains(edited.Owner, skillTestAliceOwner) {
		t.Fatalf("edit view = %+v", edited)
	}
}

func TestRevertDecodesAsAWriteView(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"))
	var reverted skillWriteView
	skillTestDecode(t, h, &reverted, "skill", "revert", "notes", "--to", "1")
	if reverted.Name != "notes" || reverted.Version != 3 || !strings.Contains(reverted.Owner, skillTestAliceOwner) {
		t.Fatalf("revert view = %+v", reverted)
	}
}

func TestShareDecodesAsAWriteView(t *testing.T) {
	st := skillTestStore(t)
	skillTestProject(t, st, "atlas", map[string]projects.Role{skillTestAliceOwner: projects.RoleWrite})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	var shared skillWriteView
	skillTestDecode(t, h, &shared, "skill", "share", "notes", "--owner", "project:atlas")
	if shared.Name != "notes" || shared.Version != 1 || !strings.Contains(shared.Owner, "atlas") || len(shared.Findings) != 0 {
		t.Fatalf("share view = %+v", shared)
	}
}

func TestAStewardNeverWritesTheLibrary(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := skillTestHub(t, st)
	ctx := withSessionPrincipal(t.Context(), "lead")
	for _, args := range [][]string{
		{"skill", "create", "notes", "--body=" + skillTestBody("notes", "x")},
		{"skill", "edit", "notes", "--body=" + skillTestBody("notes", "x")},
		{"skill", "revert", "notes", "--to", "1"},
		{"skill", "share", "notes", "--owner", "me"},
	} {
		if _, err := h.authorize(ctx, args); err == nil {
			t.Fatalf("a steward session may run %v", args)
		}
	}
}

func TestASessionReadsOnlyWhatItsPersonSees(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := authzState(t, []state.Session{{Name: "s1", Person: skillTestAliceOwner}}, map[string]string{skillTestAlice: "member", skillTestBob: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "mine", "--body="+skillTestBody("mine", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "bobs", "--body="+skillTestBody("bobs", "two"))
	rows := skillTestListRows(withSessionPrincipal(t.Context(), "s1"), t, h)
	seen := make(map[string]bool, len(rows))
	for i := range rows {
		seen[rows[i].Name] = true
	}
	if !seen["mine"] || seen["bobs"] {
		t.Fatalf("the session of alice lists %v, want mine and not bobs", seen)
	}
}

func TestASessionWithNoPersonSeesNoLibrarySkill(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := authzState(t, []state.Session{{Name: "guest"}}, map[string]string{skillTestAlice: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "mine", "--body="+skillTestBody("mine", "one"))
	guestRows := skillTestListRows(withSessionPrincipal(t.Context(), "guest"), t, h)
	for i := range guestRows {
		if guestRows[i].Name == "mine" {
			t.Fatal("a session with no person lists a library skill")
		}
	}
}

func TestAProjectTheCallerCannotSeeAnswersLikeAnUnknownOne(t *testing.T) {
	st := skillTestStore(t)
	skillTestProject(t, st, "atlas", map[string]projects.Role{skillTestAliceOwner: projects.RoleWrite})
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "plan", "--owner", "project:atlas", "--body="+skillTestBody("plan", "one"))
	_, hidden := skillTestRun(t, h, skillTestBob, "skill", "show", "plan")
	_, missing := skillTestRun(t, h, skillTestBob, "skill", "show", "ghost")
	if hidden == nil || missing == nil || strings.ReplaceAll(hidden.Error(), "plan", "ghost") != missing.Error() {
		t.Fatalf("hidden skill = %v, unknown skill = %v: they must answer alike", hidden, missing)
	}
	_, hiddenOwner := skillTestRun(t, h, skillTestBob, "skill", "create", "other", "--owner", "project:atlas", "--body="+skillTestBody("other", "x"))
	_, missingOwner := skillTestRun(t, h, skillTestBob, "skill", "create", "other", "--owner", "project:ghost", "--body="+skillTestBody("other", "x"))
	if hiddenOwner == nil || missingOwner == nil || strings.ReplaceAll(hiddenOwner.Error(), "atlas", "ghost") != missingOwner.Error() {
		t.Fatalf("hidden project owner = %v, unknown project owner = %v: they must answer alike", hiddenOwner, missingOwner)
	}
	bobRows := skillTestListRows(principalCtx(t, skillTestBob), t, h)
	for i := range bobRows {
		if bobRows[i].Name == "plan" {
			t.Fatal("a non-member lists a skill of a project with members")
		}
	}
}

func TestAProjectWithNoMembersIsOpenToAnyLinkedPerson(t *testing.T) {
	st := skillTestStore(t)
	skillTestProject(t, st, "open", nil)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--owner", "project:open", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "notes")
	skillTestMustRun(t, h, skillTestBob, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "1")
}

func TestAnUnreadableSkillAnswersAMemberLikeAnUnknownOneButTheOperatorSeesTheCause(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "broken", "--body="+skillTestBody("broken", "x"))
	if err := os.WriteFile(filepath.Join(skillLibraryRoot(st.Path()), "broken", "skill.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, unreadable := skillTestRun(t, h, skillTestBob, "skill", "show", "broken")
	_, missing := skillTestRun(t, h, skillTestBob, "skill", "show", "ghost")
	if unreadable == nil || missing == nil || strings.ReplaceAll(unreadable.Error(), "broken", "ghost") != missing.Error() {
		t.Fatalf("unreadable skill = %v, unknown skill = %v: they must answer alike", unreadable, missing)
	}
	_, operator := skillTestRun(t, h, authz.LocalPrincipal, "skill", "show", "broken")
	if operator == nil || operator.Error() == missing.Error() {
		t.Fatalf("the operator sees %v, want the cause of the unreadable record", operator)
	}
}

func TestTheSkillListGivesLibraryRowsTheirDescriptionAndScope(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	rows := skillTestListRows(principalCtx(t, skillTestAlice), t, h)
	team := skillTestRowNamed(t, rows, "team")
	if team.Scope != skillScopeOrg || team.Description != "a test skill" || team.MenuTokens == 0 {
		t.Fatalf("org row = %+v", team)
	}
	if notes := skillTestRowNamed(t, rows, "notes"); notes.Scope != skillScopeUser || notes.Description != "a test skill" {
		t.Fatalf("person row = %+v", notes)
	}
}

func TestTheSkillListLimitNeverCutsLibraryRows(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "one", "--body="+skillTestBody("one", "x"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "two", "--body="+skillTestBody("two", "y"))
	rows := skillTestListRows(principalCtx(t, skillTestAlice), t, h, "--limit", "1")
	skillTestRowNamed(t, rows, "one")
	skillTestRowNamed(t, rows, "two")
}
