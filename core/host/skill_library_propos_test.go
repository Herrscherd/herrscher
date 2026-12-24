package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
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

func skillTestJSONRun(t *testing.T, h *hub, ctx context.Context, args ...string) (string, error) {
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
	if _, err := skillTestRunCtx(t, h, session, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"), "--note=agent idea"); err != nil {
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
	encoded, err := skillTestJSONRun(t, h, principalCtx(t, skillTestAlice), "skill", "proposal", "notes", "1", "--json")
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
	if _, err := skillTestRunCtx(t, h, session, "skill", "accept", "notes", "1"); err == nil {
		t.Fatal("a session accepted a proposal")
	}
	if _, err := skillTestRunCtx(t, h, session, "skill", "refuse", "notes", "1"); err == nil {
		t.Fatal("a session refused a proposal")
	}
	if got := skillTestMustRun(t, h, skillTestAlice, "skill", "proposal", "notes", "1"); !strings.Contains(got, "open") {
		t.Fatalf("proposal after refused decisions = %q, want it still open", got)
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
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", "1"); err == nil {
		t.Fatal("a decided proposal was accepted again")
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "refuse", "notes", "1"); err == nil {
		t.Fatal("a decided proposal was refused")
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
	encoded, err := skillTestJSONRun(t, h, principalCtx(t, skillTestAlice), "skill", "proposal", "notes", "1", "--json")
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
		_, err = skillTestJSONRun(t, h, principalCtx(t, skillTestBob), append(append([]string{}, verb...), "--json")...)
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
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "propose", "core", "--body="+skillTestBody("core", "mine")); err == nil {
		t.Fatal("a proposal was recorded on a plugin skill")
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
		if _, err := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", id); err == nil {
			t.Fatalf("proposal %q was accepted as a number", id)
		}
	}
}
