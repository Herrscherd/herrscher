package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const (
	skillTestAlice      = "chat:a"
	skillTestBob        = "chat:b"
	skillTestCarol      = "chat:c"
	skillTestStranger   = "chat:stranger"
	skillTestAliceOwner = "person-chat:a"
	skillTestBobOwner   = "person-chat:b"
	skillTestCarolOwner = "person-chat:c"
	skillTestOrg        = "acme"
)

type skillTestRow struct {
	Name string `json:"name"`
}

func skillTestStore(t *testing.T) *state.State {
	t.Helper()
	return authzState(t, nil, map[string]string{skillTestAlice: "member", skillTestBob: "member", skillTestCarol: "member"})
}

func skillTestSessionStore(t *testing.T) *state.State {
	t.Helper()
	return authzState(t, []state.Session{{Name: "lead", Person: skillTestAliceOwner}}, map[string]string{skillTestAlice: "member", skillTestBob: "member", skillTestCarol: "member"})
}

func skillTestHub(t *testing.T, st *state.State) *hub {
	t.Helper()
	node, err := skillFamily(clitext.NewMessages(), func() i18n.Language { return i18n.English }, st, memorylink.NewLocal(clitext.NewMessages()))
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return testHub(t, hubNeeds{store: st, reg: reg})
}

func skillTestRunCtx(ctx context.Context, t *testing.T, h *hub, args ...string) (string, error) {
	t.Helper()
	if _, err := h.door.authorize(ctx, args); err != nil {
		return "", err
	}
	return dispatchText(ctx, h.reg, args)
}

func skillTestRun(t *testing.T, h *hub, principal string, args ...string) (string, error) {
	t.Helper()
	return skillTestRunCtx(principalCtx(t, principal), t, h, args...)
}

func skillTestMustRun(t *testing.T, h *hub, principal string, args ...string) string {
	t.Helper()
	text, err := skillTestRun(t, h, principal, args...)
	if err != nil {
		t.Fatalf("%v as %s: %v", args, principal, err)
	}
	return text
}

func skillTestLists(ctx context.Context, t *testing.T, h *hub, name string) bool {
	t.Helper()
	encoded, err := skillTestRunCtx(ctx, t, h, "skill", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []skillTestRow
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	return slices.Contains(rows, skillTestRow{Name: name})
}

func skillTestBody(name, text string) string {
	return "---\nname: " + name + "\ndescription: a test skill\n---\n" + text
}

func skillTestJoinOrg(t *testing.T, st *state.State) {
	t.Helper()
	person := skillTestBobOwner
	token := "token-" + person
	if err := st.IssueInvite(skillTestOrg, organisation.RoleMember, skillTestAliceOwner, organisation.InviteDigest(token), time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest(token), person, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func skillTestLocal() authz.Actor {
	return authz.Actor{Principal: authz.LocalPrincipal, Person: authz.LocalPersonID}
}

func skillTestCorruptRecord(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(skillview.LibraryRoot(st.Path()), name, "skill.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func skillTestLearned(t *testing.T) {
	t.Helper()
	nodes := map[string]contracts.Node{
		"agents/ana/skills/deploy": {Key: "agents/ana/skills/deploy", Kind: contracts.KindSkill, Title: "Deploy the branch", Body: "step one", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
		"skills/common":            {Key: "skills/common", Kind: contracts.KindSkill, Title: "Common", Body: "common body"},
	}
	useFakeMemory(t, &fakeMemory{nodes: nodes})
}

func withSessionPrincipal(ctx context.Context, name string) context.Context {
	return authz.WithPrincipal(ctx, authz.SessionPrincipal(name))
}

func TestAnOrgMemberReadsAnOrgSkillAndOnlyAnAdminWritesIt(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "team")
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "edit", "team", "--body="+skillTestBody("team", "bob"), "--expect", "1"); err == nil {
		t.Fatal("an org member edited the org skill")
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "team", "--body="+skillTestBody("team", "alice"), "--expect", "1")
}

func TestAProjectReaderSeesButCannotWriteAndAWriterCan(t *testing.T) {
	st := skillTestStore(t)
	if err := st.AddProject(projects.Project{Name: "atlas"}); err != nil {
		t.Fatal(err)
	}
	local := skillTestLocal()
	for person, role := range map[string]projects.Role{skillTestAliceOwner: projects.RoleWrite, skillTestBobOwner: projects.RoleRead, skillTestCarolOwner: projects.RoleWrite} {
		if err := st.AddProjectMember("atlas", person, role, local, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "plan", "--owner", "project:atlas", "--body="+skillTestBody("plan", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "plan")
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "edit", "plan", "--body="+skillTestBody("plan", "bob"), "--expect", "1"); err == nil {
		t.Fatal("a project reader edited the project skill")
	}
	skillTestMustRun(t, h, skillTestCarol, "skill", "edit", "plan", "--body="+skillTestBody("plan", "carol"), "--expect", "1")
}

func TestAMemberRemovedFromTheOrgNoLongerSeesItsSkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "team")
	if err := st.RemoveOrgMember(skillTestOrg, skillTestBobOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "show", "team"); err == nil {
		t.Fatal("a removed member still reads the org skill")
	}
}

func TestASessionNeverWritesAndReadsOnlyWhatItsPersonSees(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("s1"))
	if _, err := h.door.authorize(ctx, []string{"skill", "create", "other", "--body=" + skillTestBody("other", "x")}); err == nil {
		t.Fatal("a session may create a skill")
	}
	if _, err := h.door.authorize(ctx, []string{"skill", "edit", "notes", "--body=x"}); err == nil {
		t.Fatal("a session may edit a skill")
	}
	if _, err := h.door.authorize(ctx, []string{"skill", "revert", "notes", "--to", "1"}); err == nil {
		t.Fatal("a session may revert a skill")
	}
	if _, err := h.door.authorize(ctx, []string{"skill", "share", "notes", "--owner", "me"}); err == nil {
		t.Fatal("a session may share a skill")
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
		if _, err := h.door.authorize(ctx, args); err == nil {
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
	session := withSessionPrincipal(t.Context(), "s1")
	if !skillTestLists(session, t, h, "mine") || skillTestLists(session, t, h, "bobs") {
		t.Fatal("the session of alice must list mine and not bobs")
	}
}

func TestASessionWithNoPersonSeesNoLibrarySkill(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := authzState(t, []state.Session{{Name: "guest"}}, map[string]string{skillTestAlice: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "mine", "--body="+skillTestBody("mine", "one"))
	if skillTestLists(withSessionPrincipal(t.Context(), "guest"), t, h, "mine") {
		t.Fatal("a session with no person lists a library skill")
	}
}

func TestAProjectWithNoMembersIsOpenToAnyLinkedPerson(t *testing.T) {
	st := skillTestStore(t)
	if err := st.AddProject(projects.Project{Name: "open"}); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--owner", "project:open", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "notes")
	skillTestMustRun(t, h, skillTestBob, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "1")
}

func TestPromoteIsRefusedToASessionAndToAPrincipalWithoutAPerson(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestLearned(t)
	for _, principal := range []string{authz.SessionPrefix + "revue", skillTestStranger} {
		if _, err := skillTestRun(t, h, principal, "skill", "promote", "skills/common"); err == nil {
			t.Fatalf("%s promoted a skill", principal)
		}
	}
	if _, err := skillview.LibraryOf(st).Get("common"); err == nil {
		t.Fatal("a refused promote left a skill behind")
	}
}

func TestASessionCannotAcceptOrRefuseAProposal(t *testing.T) {
	st := skillTestSessionStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	session := withSessionPrincipal(t.Context(), "lead")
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
	encoded, err := skillTestRunCtx(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after refused session decisions = %s, want status open", encoded)
	}
}

func TestSkillSettingsFollowTheConfigFile(t *testing.T) {
	cases := map[string]struct {
		config  string
		offered bool
		roots   []string
	}{
		"unset":      {config: `{}`, offered: true},
		"on":         {config: `{"skills":{"enabled":true,"roots":["/srv/skills"]}}`, offered: true, roots: []string{"/srv/skills"}},
		"off":        {config: `{"skills":{"enabled":false}}`},
		"unreadable": {config: `{not json`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
			if err := os.MkdirAll(filepath.Dir(config.DefaultPath()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(config.DefaultPath(), []byte(tc.config), 0o600); err != nil {
				t.Fatal(err)
			}
			settings := skillSettings()
			if settings.Offered != tc.offered || !slices.Equal(settings.Roots, tc.roots) {
				t.Fatalf("settings = %+v, want offered %v and roots %v", settings, tc.offered, tc.roots)
			}
		})
	}
}

func TestActivatingForAnAgentReachesItsHomeAndTheState(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if _, err := agent.NewStore(statedir.DefaultAgents()).Create(agent.CreateSpec{Name: "writer"}); err != nil {
		t.Fatal(err)
	}
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "create", "web", "--body="+skillTestBody("web", "x"))
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "activate", "web", "--agent", "writer")
	if !st.SkillAgentUseHas("writer", "web") {
		t.Fatal("the activation did not reach the set of the agent in the state")
	}
	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "activate", "web", "--agent", "ghost"); err == nil {
		t.Fatal("a skill was activated for an agent that has no home")
	}
}
