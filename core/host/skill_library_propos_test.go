package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func skillTestSessionStore(t *testing.T) *state.State {
	t.Helper()
	return authzState(t, []state.Session{{Name: "lead", Person: skillTestAliceOwner}}, map[string]string{skillTestAlice: "member", skillTestBob: "member", skillTestCarol: "member"})
}

func skillTestSessionCtx(t *testing.T, session string) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.SessionPrincipal(session))
}

func skillTestJSONRun(ctx context.Context, t *testing.T, h *hub, args ...string) (string, error) {
	t.Helper()
	if _, err := h.authorize(ctx, args); err != nil {
		return "", err
	}
	return dispatchText(ctx, h.reg, args)
}

func skillTestPlugin(t *testing.T, st *state.State, name string) {
	t.Helper()
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, skillTestAliceOwner)
	if err != nil {
		t.Fatal(err)
	}
	author, err := skilllibrary.NewAuthor(skillTestAliceOwner)
	if err != nil {
		t.Fatal(err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourcePlugin}
	if _, _, err := skilllibrary.Open(skillLibraryRoot(st.Path()), nil).Create(t.Context(), spec, author, skillTestContent(t, skillTestBody(name, "shipped")), "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestASessionProposalLeavesTheSkillAsItWasAndIsRecordedAsAnAgentOne(t *testing.T) {
	st := skillTestSessionStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	session := skillTestSessionCtx(t, "lead")
	if _, err := skillTestRunCtx(session, t, h, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"), "--note=agent idea"); err != nil {
		t.Fatalf("session propose: %v", err)
	}
	versions := skillTestMustRun(t, h, skillTestAlice, "skill", "versions", "notes")
	if strings.Contains(versions, "version 2") {
		t.Fatalf("a proposal made version 2: %q", versions)
	}
	detail := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1")
	if !strings.Contains(detail, "agent idea") {
		t.Fatalf("proposal = %q, want its note", detail)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"origin":"agent"`) || !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal json = %s, want origin agent and status open", encoded)
	}
}

func TestASessionCannotAcceptOrRefuseAProposal(t *testing.T) {
	st := skillTestSessionStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	session := skillTestSessionCtx(t, "lead")
	_, acceptErr := skillTestRunCtx(session, t, h, "skill", "accept", "notes", "1")
	if acceptErr == nil || !strings.Contains(acceptErr.Error(), "`skill accept` is never run for a session") {
		t.Fatalf("a session accept = %v, want the never-for-a-session message", acceptErr)
	}
	_, refuseErr := skillTestRunCtx(session, t, h, "skill", "refuse", "notes", "1")
	if refuseErr == nil || !strings.Contains(refuseErr.Error(), "`skill refuse` is never run for a session") {
		t.Fatalf("a session refuse = %v, want the never-for-a-session message", refuseErr)
	}
	if got := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes"); !strings.Contains(got, "version 1") {
		t.Fatalf("show after refused session decisions = %q, want version 1 still current", got)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after refused session decisions = %s, want status open", encoded)
	}
}

func TestTheOwnerAcceptsAProposalAndADecidedOneCannotBeDecidedAgain(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "accept", "notes", "1")
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	if !strings.Contains(text, "version 2") || !strings.Contains(text, "two") {
		t.Fatalf("show after accept = %q, want version 2 with the proposed body", text)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", "1"); err == nil || !strings.Contains(err.Error(), "is no longer open") {
		t.Fatalf("accept of a decided proposal = %v, want the no-longer-open message", err)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "refuse", "notes", "1"); err == nil || !strings.Contains(err.Error(), "is no longer open") {
		t.Fatalf("refuse of a decided proposal = %v, want the no-longer-open message", err)
	}
	if got := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes"); !strings.Contains(got, "version 2") || strings.Contains(got, "version 3") {
		t.Fatalf("show after the rejected second decisions = %q, want version 2 only", got)
	}
}

func TestAMovedBaseRefusesAcceptUntilTheExpectedVersionIsNamed(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "three"), "--expect", "1")
	_, err := skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", "1")
	if err == nil {
		t.Fatal("accept on a moved base succeeded")
	}
	if !strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "2") {
		t.Fatalf("moved refusal = %q, want both version numbers", err)
	}
	if strings.Contains(skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes"), "version 3") {
		t.Fatal("the refused accept made a version")
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "accept", "notes", "1", "--expect", "2")
}

func TestARefusedProposalKeepsItsReasonAndCannotBeAccepted(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "refuse", "notes", "1", "--reason=off topic")
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"reason":"off topic"`) || !strings.Contains(encoded, `"status":"refused"`) {
		t.Fatalf("refused proposal json = %s, want its reason and status refused", encoded)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", "1"); err == nil {
		t.Fatal("a refused proposal was accepted")
	}
}

func TestAStrangerSeesEveryProposalVerbAsAnUnknownSkill(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "private"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	_, missing := skillTestRun(t, h, skillTestBob, "skill", "show", "ghost")
	if missing == nil {
		t.Fatal("show of a missing skill succeeded")
	}
	want := strings.ReplaceAll(missing.Error(), "ghost", "notes")
	verbs := [][]string{
		{"skill", "proposals", "notes"},
		{"skill", "proposal", "notes", "1"},
		{"skill", "propose", "notes", "--body=" + skillTestBody("notes", "three")},
		{"skill", "accept", "notes", "1"},
		{"skill", "refuse", "notes", "1"},
	}
	for _, verb := range verbs {
		_, err := skillTestRun(t, h, skillTestBob, verb...)
		assertStrangerUnknown(t, verb, err, want)
		_, err = skillTestJSONRun(principalCtx(t, skillTestBob), t, h, append(append([]string{}, verb...), "--json")...)
		assertStrangerUnknown(t, append(verb, "--json"), err, want)
	}
}

func assertStrangerUnknown(t *testing.T, args []string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%v as a stranger succeeded", args)
	}
	if err.Error() != want {
		t.Fatalf("%v as a stranger = %q, want the unknown-skill message %q", args, err, want)
	}
}

func TestAProposalOnAPluginSkillIsRefused(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestPlugin(t, st, "core")
	_, err := skillTestRun(t, h, skillTestAlice, "skill", "propose", "core", "--body="+skillTestBody("core", "mine"))
	if err == nil || !strings.Contains(err.Error(), "comes from a plugin and is read-only") {
		t.Fatalf("a proposal on a plugin skill = %v, want the read-only message", err)
	}
	if _, err := os.Stat(filepath.Join(skillLibraryRoot(st.Path()), "core", "proposals")); err == nil {
		t.Fatal("a refused proposal left a proposals directory")
	}
}

func TestAProposalNumberMustBeAPositiveInteger(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	for _, id := range []string{"abc", "0", "-1"} {
		_, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", id)
		if err == nil || !strings.Contains(err.Error(), id+" is not a proposal number") {
			t.Fatalf("proposal %q = %v, want the not-a-proposal-number message", id, err)
		}
		_, err = skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", id)
		if err == nil || !strings.Contains(err.Error(), id+" is not a proposal number") {
			t.Fatalf("accept %q = %v, want the not-a-proposal-number message", id, err)
		}
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", "9"); err == nil || !strings.Contains(err.Error(), "no proposal 9 on notes") {
		t.Fatalf("unknown number = %v, want the no-proposal message", err)
	}
}

func TestASessionOfTheLocalOperatorCannotProposeFromADisk(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead", Person: skillTestAliceOwner}, {Name: "ops", Person: authz.LocalPersonID}}, map[string]string{skillTestAlice: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	folder := t.TempDir()
	_, err := skillTestRunCtx(skillTestSessionCtx(t, "ops"), t, h, "skill", "propose", "notes", "--from="+folder)
	want := "--from reads the daemon's disk: a session cannot use it, give the content with --body"
	if err == nil || err.Error() != want {
		t.Fatalf("session propose --from = %v, want %q", err, want)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1"); err == nil {
		t.Fatal("the refused session proposal was recorded")
	}
}

func TestAnUnreadableProposalNeverFailsTheListAndOnlyTheOperatorSeesIt(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead", Person: skillTestAliceOwner}, {Name: "ops", Person: authz.LocalPersonID}}, map[string]string{skillTestAlice: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	if err := os.MkdirAll(filepath.Join(skillLibraryRoot(st.Path()), "notes", "proposals", "7"), 0o755); err != nil {
		t.Fatal(err)
	}
	member, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposals", "--json")
	if err != nil {
		t.Fatalf("list with an unreadable proposal: %v", err)
	}
	if !strings.Contains(member, `"skill":"notes"`) || strings.Contains(member, `"id":7`) {
		t.Fatalf("member list = %s, want the open proposal and no unreadable entry", member)
	}
	operator, err := skillTestJSONRun(skillTestSessionCtx(t, "ops"), t, h, "skill", "proposals", "--json")
	if err != nil {
		t.Fatalf("operator list: %v", err)
	}
	if !strings.Contains(operator, `"skill":"notes","id":7`) {
		t.Fatalf("operator list = %s, want the unreadable proposal 7 named", operator)
	}
}

func TestAProjectReaderProposesButCannotAcceptOrRefuse(t *testing.T) {
	st := skillTestStore(t)
	skillTestProject(t, st, "atlas", map[string]projects.Role{skillTestAliceOwner: projects.RoleWrite, skillTestBobOwner: projects.RoleRead})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--owner", "project:atlas", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "accept", "notes", "1"); err == nil {
		t.Fatal("a project reader accepted a proposal")
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "refuse", "notes", "1"); err == nil {
		t.Fatal("a project reader refused a proposal")
	}
	if got := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes"); !strings.Contains(got, "version 1") || strings.Contains(got, "two") {
		t.Fatalf("show after a reader's decisions = %q, want version 1 unchanged", got)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestBob), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after a reader's decisions = %s, want status open", encoded)
	}
}
