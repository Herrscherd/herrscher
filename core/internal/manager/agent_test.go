package manager

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAgentListJSON(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agentCreateRun(context.Background(),
		args("name", "Roblox Dev", "soul", "PERSONA", "backend", "cedar", "tags", "role:scripter luau")); err != nil {
		t.Fatalf("create: %v", err)
	}
	out, err := cli.Plain(h.agentListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var got []struct {
		Name    string   `json:"name"`
		Tags    []string `json:"tags"`
		Backend string   `json:"backend"`
		Soul    string   `json:"soul"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if len(got) != 1 || got[0].Name != "roblox-dev" || got[0].Backend != "cedar" || got[0].Soul != "PERSONA" {
		t.Fatalf("unexpected: %+v", got)
	}
	found := false
	for _, tag := range got[0].Tags {
		if tag == "role:scripter" {
			found = true
		}
	}
	if !found {
		t.Fatalf("role:scripter tag missing: %+v", got[0].Tags)
	}
}

func TestAgentShowJSON(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agentCreateRun(context.Background(),
		args("name", "reviewer", "soul", "You review diffs.", "tags", "role:reviewer")); err != nil {
		t.Fatalf("create: %v", err)
	}
	out, err := cli.Plain(h.agentShowRun(context.Background(), contracts.Input{Args: map[string]string{"name": "reviewer"}, JSON: true}))
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	var got struct {
		Name string `json:"name"`
		Soul string `json:"soul"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if got.Name != "reviewer" || !strings.Contains(got.Soul, "review diffs") {
		t.Fatalf("unexpected: %+v", got)
	}
	if _, err := h.agentShowRun(context.Background(), contracts.Input{Args: map[string]string{"name": "nope"}}); err == nil {
		t.Fatal("expected error for unknown agent")
	}
}

func TestAgentCreateAndList(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")

	out, err := cli.Plain(h.agentListRun(context.Background(), args()))
	if err != nil || !strings.Contains(out, "No agents") {
		t.Fatalf("empty list: out=%q err=%v", out, err)
	}

	if _, err = h.agentCreateRun(context.Background(), args("name", "Roblox Dev", "soul", "PERSONA", "backend", "cedar", "cmd", "cedar --model gum-5.6")); err != nil {
		t.Fatal(err)
	}
	if a, ok := h.agents.Get("roblox-dev"); !ok || a.Backend != "cedar" || a.Cmd != "cedar --model gum-5.6" {
		t.Fatalf("agent should exist under slug roblox-dev")
	}

	out, err = cli.Plain(h.agentListRun(context.Background(), args()))
	if err != nil || !strings.Contains(out, "roblox-dev") {
		t.Fatalf("list should mention agent: out=%q err=%v", out, err)
	}
}

func TestAgentCreateRefusesTheRemovedMCPParameter(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	_, err := h.agentCreateRun(context.Background(), args("name", "roblox", "mcp", "neublox serve"))
	if !errors.Is(err, ErrAgentMCPRemoved) {
		t.Fatalf("agent create --mcp = %v, want ErrAgentMCPRemoved", err)
	}
	if _, ok := h.agents.Get("roblox"); ok {
		t.Fatal("a refused agent create must not create the agent")
	}
}

func TestAgentCreateRejectsBadName(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agentCreateRun(context.Background(), args("name", "🙂")); err == nil {
		t.Fatal("expected rejection of unusable name")
	}
}

func TestAgentCreateMissingName(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agentCreateRun(context.Background(), args()); err == nil {
		t.Fatal("expected error when name missing")
	}
}

func TestSessionCreateWithAgentMaterializes(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	worktreeDir := t.TempDir()
	wt.path = worktreeDir
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "cedar"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMCPServers([]state.MCPServer{{Name: "neublox", Transport: agent.TransportStdio, Command: "neublox", Args: []string{"serve", "--project", "{{WORKTREE}}"}, Status: state.MCPPending}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMCPAgentUse("roblox", "neublox", true); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "roblox")); err != nil {
		t.Fatal(err)
	}

	mcp, err := os.ReadFile(filepath.Join(worktreeDir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatalf("read .mcp.json: %v", err)
	}
	if !strings.Contains(string(mcp), worktreeDir) || strings.Contains(string(mcp), "{{WORKTREE}}") {
		t.Fatalf(".mcp.json not substituted:\n%s", mcp)
	}
	if !strings.Contains(string(mcp), `"neublox"`) {
		t.Fatalf(".mcp.json missing neublox:\n%s", mcp)
	}

	settings, err := os.ReadFile(filepath.Join(worktreeDir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatalf("read the workspace: %v", err)
	}
	if strings.Contains(string(settings), "enableAllProjectMcpServers") {
		t.Fatalf("the workspace approves every project server:\n%s", settings)
	}

	if persona := workspacePersona(t, worktreeDir); persona != "PERSONA" {
		t.Fatalf("the workspace persona = %q, want PERSONA", persona)
	}

	sess, _ := st.FindSession("demo")
	if sess.Agent != "roblox" {
		t.Fatalf("session.Agent = %q, want roblox", sess.Agent)
	}
	if sess.Vendor != "cedar" {
		t.Fatalf("session.Vendor = %q, want cedar inherited from agent", sess.Vendor)
	}
}

func TestSessionCreateInheritsAgentCmd(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "default-cmd")
	wt.path = t.TempDir()
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "bob", Soul: "P", Backend: "cedar", Cmd: "cedar --model gum-5.6"}); err != nil {
		t.Fatalf("create agent: %v", err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "s1", "agent", "bob")); err != nil {
		t.Fatalf("create s1: %v", err)
	}
	s1, _ := st.FindSession("s1")
	if s1.Cmd != "cedar --model gum-5.6" {
		t.Fatalf("s1.Cmd = %q, want inherited agent cmd", s1.Cmd)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "s2", "agent", "bob", "cmd", "banyan")); err != nil {
		t.Fatalf("create s2: %v", err)
	}
	s2, _ := st.FindSession("s2")
	if s2.Cmd != "banyan" {
		t.Fatalf("s2.Cmd = %q, want explicit override", s2.Cmd)
	}
}

func TestSessionCreateUnknownAgentRollsBack(t *testing.T) {
	h, d, _, wt, _, st := newTestHandler(t, "")
	worktreeDir := t.TempDir()
	wt.path = worktreeDir
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "ghost")); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if len(wt.removed) != 1 {
		t.Fatalf("worktree should be rolled back: %+v", wt.removed)
	}
	if len(d.created) != 0 {
		t.Fatalf("no channel should be created: %+v", d.created)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("session must not persist")
	}
}

func TestSessionCreateAgentRefusesShared(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "roblox", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "roblox", "shared", "true")); err == nil {
		t.Fatal("expected error: an agent session cannot run in the main checkout")
	}
}

func TestSessionCreateWithAgentOutsideGitGetsAScratchDirectory(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.path = ""
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "roblox")); err != nil {
		t.Fatalf("a session with no repository to cut a worktree from must still get a place: %v", err)
	}

	sess, ok := st.FindSession("demo")
	if !ok || !sess.Scratch {
		t.Fatalf("session should be marked scratch: %+v", sess)
	}
	if len(wt.scratched) != 1 {
		t.Fatalf("expected one scratch directory: %+v", wt.scratched)
	}
	if sess.Worktree == "" || sess.Dir != sess.Worktree {
		t.Fatalf("session should run in its scratch directory: %+v", sess)
	}
	if persona := workspacePersona(t, sess.Worktree); persona != "PERSONA" {
		t.Fatalf("persona not materialized: %q", persona)
	}

	if _, err := h.sessionCloseRun(context.Background(), args("name", "demo")); err != nil {
		t.Fatalf("close: %v", err)
	}
	if len(wt.removedScrap) != 1 || len(wt.removed) != 0 {
		t.Fatalf("close should delete the scratch directory and ask git for nothing: scratch=%+v worktree=%+v", wt.removedScrap, wt.removed)
	}
	if _, err := os.Stat(sess.Worktree); !os.IsNotExist(err) {
		t.Fatalf("scratch directory should be gone, stat err = %v", err)
	}
}

func TestSessionCreateDoesNotRollBackAReusedScratchDirectory(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.path = ""
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "roblox", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "roblox")); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("demo")
	root := filepath.Dir(filepath.Dir(sess.Worktree))
	if err := os.MkdirAll(wt.ScratchPath(root, "back"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "back", "agent", "ghost")); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if len(wt.removedScrap) != 0 {
		t.Fatalf("a directory that predates this call is not the rollback's to remove: %+v", wt.removedScrap)
	}
	if _, err := os.Stat(wt.ScratchPath(root, "back")); err != nil {
		t.Fatalf("the returning session's directory should still be there: %v", err)
	}
}

func TestSessionCreateNoAgentUnchanged(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	worktreeDir := t.TempDir()
	wt.path = worktreeDir
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktreeDir, backendfixture.WorkspaceFile)); err == nil {
		t.Fatal("no agent → no provisioning files should be written")
	}
	sess, _ := st.FindSession("demo")
	if sess.Agent != "" {
		t.Fatalf("session.Agent should be empty, got %q", sess.Agent)
	}
}

func TestSessionCreateDoesNotRollBackAReusedWorktree(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.path = t.TempDir()
	wt.preExisting = true
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "agent", "ghost")); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if len(wt.removed) != 0 {
		t.Fatalf("a reused worktree is not the rollback's to remove: %+v", wt.removed)
	}
}

func workspacePersona(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document.Persona
}
