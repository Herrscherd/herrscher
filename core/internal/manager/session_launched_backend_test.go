package manager

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func preparedDocument(t *testing.T, dir string) backendfixture.Workspace {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func requirePreparedFor(t *testing.T, document backendfixture.Workspace, kind string, hooked bool) {
	t.Helper()
	if document.Kind != kind {
		t.Fatalf("the workspace was prepared for %q, want the launched %q", document.Kind, kind)
	}
	if got := len(document.Hooks) > 0; got != hooked {
		t.Fatalf("%s workspace: hooks = %+v, want hooked = %v", kind, document.Hooks, hooked)
	}
}

func gateLikeTheFixtures(vendor string) error {
	if vendor == "cypress" || vendor == "acacia" || vendor == "" {
		return localized.CauseError("agent exposes no permission hook")
	}
	return nil
}

func twoAgentHandler(t *testing.T) (*Handler, *state.State) {
	t.Helper()
	h, st := refreshHandler(t)
	store := agent.NewStore(t.TempDir())
	for _, kind := range []string{"banyan", "cypress"} {
		if _, err := store.Create(agent.CreateSpec{Name: "of-" + kind, Soul: "SOUL OF " + kind, Backend: kind}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetMCPAgentUse("of-"+kind, "alpha", true); err != nil {
			t.Fatal(err)
		}
	}
	h.agents = store
	h.approvals = approval.Gates(gateLikeTheFixtures)
	return h, st
}

func TestProvisionAgentPreparesTheBackendTheSessionLaunches(t *testing.T) {
	for _, tc := range []struct {
		agent, vendor string
		hooked        bool
	}{
		{agent: "of-cypress", vendor: "banyan", hooked: true},
		{agent: "of-banyan", vendor: "cypress"},
		{agent: "of-banyan", vendor: "", hooked: true},
	} {
		h, _ := twoAgentHandler(t)
		dir := t.TempDir()
		req := &createRequest{name: "child", runtime: launch.Runtime{Agent: tc.agent, Vendor: tc.vendor}, mode: "strict"}
		if _, err := h.provisionAgent(t.Context(), req, &fakeWT{}, "repo", &workspace{path: dir}); err != nil {
			t.Fatal(err)
		}
		document := preparedDocument(t, dir)
		want := tc.vendor
		if want == "" {
			want = "banyan"
		}
		requirePreparedFor(t, document, want, tc.hooked)
		if !strings.HasPrefix(document.Persona, "SOUL OF ") || !servesSelfTools(t, dir) || len(mcpServerNames(t, dir)) != 1 {
			t.Fatalf("%s on %s: workspace = %+v, want the persona, the MCP server and the self tools", tc.agent, want, document)
		}
		warned := strings.Contains(h.approvalsNote(*req, workspace{path: dir}), "ungated")
		if warned == tc.hooked {
			t.Fatalf("%s on %s: warned ungated = %v, hooked = %v", tc.agent, want, warned, tc.hooked)
		}
	}
}

func TestSessionSwitchPreparesTheBackendItSwitchesTo(t *testing.T) {
	for _, agentName := range []string{"of-banyan", "of-cypress", ""} {
		h, st := twoAgentHandler(t)
		dir := t.TempDir()
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Agent: agentName, Vendor: "cypress", Cmd: "agent", Approvals: "strict", Worktree: dir}, nil); err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			vendor, cmd string
			hooked      bool
		}{{"banyan", "banyan", true}, {"cypress", "agent", false}} {
			out, err := plain(h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", step.vendor, "cmd", step.cmd, "handoff", "none")))
			if err != nil {
				t.Fatal(err)
			}
			requirePreparedFor(t, preparedDocument(t, dir), step.vendor, step.hooked)
			if warned := strings.Contains(out, "ungated"); warned == step.hooked {
				t.Fatalf("switch to %s replied %q although hooked = %v", step.vendor, out, step.hooked)
			}
		}
	}
}

func TestSessionSwitchGoesBackWhenTheNewBackendCannotBePrepared(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "banyan", Cmd: "banyan", Worktree: dir}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", "undeclared", "cmd", "x", "handoff", "none")); err == nil {
		t.Fatal("a switch to a backend that cannot be prepared succeeded")
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "banyan" {
		t.Fatalf("vendor = %q after the failed switch, want banyan", sess.Vendor)
	}
}

func TestSessionSwitchNeedsItsWorkspaceOnlyWhenItIsGated(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
	}{{mode: "", want: "banyan"}, {mode: "strict", want: "cypress"}} {
		h, _, sup, _, _, st := newTestHandler(t, "")
		h.approvals = approval.Gates(gateLikeTheFixtures)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".herrscher"), []byte("in the way"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "cypress", Cmd: "agent", Approvals: tc.mode, ResumeToken: "tok", Worktree: dir}, nil); err != nil {
			t.Fatal(err)
		}
		_, err := h.sessionSwitchRun(t.Context(), args("name", "s1", "vendor", "banyan", "cmd", "banyan", "handoff", "none"))
		sess, _ := st.FindSession("s1")
		if sess.Vendor != tc.want || (err != nil) != (tc.mode != "") {
			t.Fatalf("mode %q: vendor = %q, err = %v, want vendor %q", tc.mode, sess.Vendor, err, tc.want)
		}
		if tc.mode != "" && (len(sup.started) != 0 || sess.ResumeToken != "tok") {
			t.Fatalf("the refused switch restarted %v and left the token %q", sup.started, sess.ResumeToken)
		}
	}
}

func TestASessionThatAsksForApprovalsRecordsTheBackendItLaunches(t *testing.T) {
	for mode, want := range map[string]string{"strict": "banyan", "": ""} {
		h, _ := twoAgentHandler(t)
		launchWorld(h).Commands = map[string]string{"": "banyan"}
		req := &createRequest{name: "s1", mode: mode}
		if _, err := h.provisionSessionMCP(t.Context(), req, &workspace{path: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if req.runtime.Vendor != want {
			t.Fatalf("mode %q recorded the vendor %q, want %q", mode, req.runtime.Vendor, want)
		}
	}
}

func TestHookApprovalsWritesTheHookOfAnApprovalModeSetElsewhere(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "banyan", Worktree: dir, Approvals: "strict"}, nil); err != nil {
		t.Fatal(err)
	}
	if note := h.HookApprovals(t.Context(), "s1"); note != "" {
		t.Fatalf("HookApprovals = %q, want no warning", note)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "banyan", true)
}

func TestASessionWithoutAgentIsHookedOnlyOnceItAsksForApprovals(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "banyan", Worktree: dir}, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "banyan", false)
	out, err := plain(h.sessionSetModeRun(t.Context(), args("name", "s1", "mode", "strict")))
	if err != nil {
		t.Fatal(err)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "banyan", true)
	if strings.Contains(out, "ungated") {
		t.Fatalf("set-mode replied %q for a session it gated", out)
	}
}

func TestSetModeSaysWhenTheHookCannotBeWritten(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".herrscher"), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "banyan", Worktree: dir}, nil); err != nil {
		t.Fatal(err)
	}
	out, err := plain(h.sessionSetModeRun(t.Context(), args("name", "s1", "mode", "strict")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "the hook could not be written") {
		t.Fatalf("set-mode replied %q, want the hook failure", out)
	}
}

func TestSessionCreateSaysWhenTheHookCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".herrscher"), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := gateHandler(t, dir, everyCallGated())
	out, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo", "approvals", "strict")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "the hook could not be written") {
		t.Fatalf("create replied %q, want the hook failure", out)
	}
}

func TestRefreshMCPKeepsTheNoticeOfTheServersLeftOut(t *testing.T) {
	h, st := refreshHandler(t)
	h.agents = storeWithProfiles(t, `{"worker": ["alpha"]}`)
	dir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "child", Parent: "lead", Agent: "roblox", Vendor: "banyan", Language: "fr", Worktree: dir}, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.RefreshMCP(t.Context(), "child"); err != nil {
		t.Fatal(err)
	}
	if persona := preparedDocument(t, dir).Persona; !strings.Contains(persona, "écarte beta") {
		t.Fatalf("persona = %q, want the notice of the dropped server in the session's language", persona)
	}
}

func storeWithProfiles(t *testing.T, profiles string) *agent.Store {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	created, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(created.Home, "mcp-profiles.json"), []byte(profiles), 0o600); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestAnUnsupportedServerIsNamedInTheOperatorsLanguage(t *testing.T) {
	err := &contracts.UnsupportedServerError{Backend: "Cedar", Server: "docs", Transport: "http"}
	key, params, ok := MaterializeProblem(err, "")
	if !ok || key != clitext.HostErrMCPTransport || params[clitext.ParamServer] != "docs" || params[clitext.ParamProvider] != "Cedar" {
		t.Fatalf("MaterializeProblem = %q, %v, %v", key, params, ok)
	}
}
