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
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

func gateLikeTheFixtures(vendor string) (string, string) {
	if vendor == "cursor" || vendor == "antigravity" || vendor == "" {
		return "", "agent exposes no permission hook"
	}
	return string(contracts.GrainTool), ""
}

func twoAgentHandler(t *testing.T) (*Handler, *state.State) {
	t.Helper()
	h, st := refreshHandler(t)
	store := agent.NewStore(t.TempDir())
	for _, kind := range []string{"claude", "cursor"} {
		if _, err := store.Create(agent.CreateSpec{Name: "of-" + kind, Soul: "SOUL OF " + kind, Backend: kind}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetMCPAgentUse("of-"+kind, "alpha", true); err != nil {
			t.Fatal(err)
		}
	}
	h.agents = store
	h.SetGateResolver(gateLikeTheFixtures)
	return h, st
}

func TestProvisionAgentPreparesTheBackendTheSessionLaunches(t *testing.T) {
	for _, tc := range []struct {
		agent, vendor string
		hooked        bool
	}{
		{agent: "of-cursor", vendor: "claude", hooked: true},
		{agent: "of-claude", vendor: "cursor"},
		{agent: "of-claude", vendor: "", hooked: true},
	} {
		h, _ := twoAgentHandler(t)
		dir := t.TempDir()
		req := &createRequest{name: "child", runtime: runtimeChoice{agent: tc.agent, vendor: tc.vendor}, mode: "strict"}
		if _, err := h.provisionAgent(t.Context(), req, &fakeWT{}, "repo", &workspace{path: dir}); err != nil {
			t.Fatal(err)
		}
		document := preparedDocument(t, dir)
		want := tc.vendor
		if want == "" {
			want = "claude"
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
	for _, agentName := range []string{"of-claude", "of-cursor", ""} {
		h, st := twoAgentHandler(t)
		dir := t.TempDir()
		if err := st.AddSession(state.Session{Name: "s1", Agent: agentName, Vendor: "cursor", Cmd: "agent", Approvals: "strict", Worktree: dir}); err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			vendor, cmd string
			hooked      bool
		}{{"claude", "claude", true}, {"cursor", "agent", false}} {
			out, err := cli.Plain(h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", step.vendor, "cmd", step.cmd, "handoff", "none")))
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
	if err := st.AddSession(state.Session{Name: "s1", Vendor: "claude", Cmd: "claude", Worktree: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", "undeclared", "cmd", "x", "handoff", "none")); err == nil {
		t.Fatal("a switch to a backend that cannot be prepared succeeded")
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "claude" {
		t.Fatalf("vendor = %q after the failed switch, want claude", sess.Vendor)
	}
}

func TestSessionSwitchNeedsItsWorkspaceOnlyWhenItIsGated(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
	}{{mode: "", want: "claude"}, {mode: "strict", want: "cursor"}} {
		h, _, sup, _, _, st := newTestHandler(t, "")
		h.SetGateResolver(gateLikeTheFixtures)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".herrscher"), []byte("in the way"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := st.AddSession(state.Session{Name: "s1", Vendor: "cursor", Cmd: "agent", Approvals: tc.mode, ResumeToken: "tok", Worktree: dir}); err != nil {
			t.Fatal(err)
		}
		_, err := h.sessionSwitchRun(t.Context(), args("name", "s1", "vendor", "claude", "cmd", "claude", "handoff", "none"))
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
	for mode, want := range map[string]string{"strict": "claude", "": ""} {
		h, _ := twoAgentHandler(t)
		h.resolveVendor = func(string, string, string) (string, error) { return "claude", nil }
		req := &createRequest{name: "s1", mode: mode}
		if _, err := h.provisionSessionMCP(t.Context(), req, &workspace{path: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if req.runtime.vendor != want {
			t.Fatalf("mode %q recorded the vendor %q, want %q", mode, req.runtime.vendor, want)
		}
	}
}

func TestHookApprovalsWritesTheHookOfAnApprovalModeSetElsewhere(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := st.AddSession(state.Session{Name: "s1", Vendor: "claude", Worktree: dir, Approvals: "strict"}); err != nil {
		t.Fatal(err)
	}
	if note := h.HookApprovals(t.Context(), "s1"); note != "" {
		t.Fatalf("HookApprovals = %q, want no warning", note)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "claude", true)
}

func TestASessionWithoutAgentIsHookedOnlyOnceItAsksForApprovals(t *testing.T) {
	h, st := twoAgentHandler(t)
	dir := t.TempDir()
	if err := st.AddSession(state.Session{Name: "s1", Vendor: "claude", Worktree: dir}); err != nil {
		t.Fatal(err)
	}
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "claude", false)
	out, err := cli.Plain(h.sessionSetModeRun(t.Context(), args("name", "s1", "mode", "strict")))
	if err != nil {
		t.Fatal(err)
	}
	requirePreparedFor(t, preparedDocument(t, dir), "claude", true)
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
	if err := st.AddSession(state.Session{Name: "s1", Vendor: "claude", Worktree: dir}); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(h.sessionSetModeRun(t.Context(), args("name", "s1", "mode", "strict")))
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
	h := gateHandler(t, dir, "tool", "")
	out, err := cli.Plain(h.sessionCreateRun(context.Background(), args("name", "demo", "approvals", "strict")))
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
	if err := st.AddSession(state.Session{Name: "lead"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "child", Parent: "lead", Agent: "roblox", Vendor: "claude", Language: "fr", Worktree: dir}); err != nil {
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
	created, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(created.Home, "mcp-profiles.json"), []byte(profiles), 0o600); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestAnUnsupportedServerIsNamedInTheOperatorsLanguage(t *testing.T) {
	err := &contracts.UnsupportedServerError{Backend: "Codex", Server: "docs", Transport: "http"}
	key, params, ok := MaterializeProblem(err, "")
	if !ok || key != clitext.HostErrMCPTransport || params[clitext.ParamServer] != "docs" || params[clitext.ParamProvider] != "Codex" {
		t.Fatalf("MaterializeProblem = %q, %v, %v", key, params, ok)
	}
}
