package manager

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func refreshHandler(t *testing.T) (*Handler, *state.State) {
	t.Helper()
	h, _, _, _, _, st := newTestHandler(t, "")
	h.agents = profiledStore(t, st, "")
	return h, st
}

func addRefreshSession(t *testing.T, st *state.State, sess state.Session) {
	t.Helper()
	sess.Approvals = approval.ModeBypass.String()
	if err := st.AddSession(sess); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshMCPWritesTheProviderFilesOfAnAgentSession(t *testing.T) {
	h, st := refreshHandler(t)
	wt := t.TempDir()
	addRefreshSession(t, st, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	if got := mcpServerNames(t, wt); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("agent session .mcp.json holds %v, want alpha and beta", got)
	}
}

func TestRefreshMCPApprovesExactlyTheGeneratedServersOfAnAgentlessSession(t *testing.T) {
	h, st := refreshHandler(t)
	wt := t.TempDir()
	if err := st.AddMCPServers([]state.MCPServer{{Name: "docs", Transport: agent.TransportStdio, Command: "docs-bin", Status: state.MCPPending}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	addRefreshSession(t, st, state.Session{Name: "s1", Worktree: wt})
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	if got := mcpServerNames(t, wt); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("agentless session .mcp.json holds %v, want docs", got)
	}
	document := settingsDocument(t, filepath.Join(wt, ".claude", "settings.json"))
	if _, global := document["enableAllProjectMcpServers"]; global {
		t.Fatal("an agentless session must not approve every project server globally")
	}
	var approved []string
	if err := json.Unmarshal(document["enabledMcpjsonServers"], &approved); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(approved, []string{"docs"}) {
		t.Fatalf("enabledMcpjsonServers = %v, want the exact generated list docs", approved)
	}
}

func TestRefreshMCPOfAnUnknownSessionFails(t *testing.T) {
	h, _ := refreshHandler(t)
	if _, ok := errors.AsType[*SessionNotFoundError](h.RefreshMCP(t.Context(), "ghost")); !ok {
		t.Fatal("RefreshMCP of an unknown session must report SessionNotFoundError")
	}
}

func TestRefreshMCPWithoutWorktreeWritesNothing(t *testing.T) {
	h, st := refreshHandler(t)
	dir := t.TempDir()
	t.Chdir(dir)
	addRefreshSession(t, st, state.Session{Name: "s1", Agent: "roblox"})
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a session without worktree wrote %d entries in the working directory", len(entries))
	}
}

func TestChangeMCPUseRegeneratesTheSessionsWhoseServersChange(t *testing.T) {
	h, st := refreshHandler(t)
	wt := t.TempDir()
	addRefreshSession(t, st, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPAgentUse("roblox", "alpha", false) })
	if err != nil {
		t.Fatal(err)
	}
	if got := mcpServerNames(t, wt); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("after the change .mcp.json holds %v, want beta only", got)
	}
}

func TestChangeMCPUseRevertsWhenARegenerationFails(t *testing.T) {
	h, st := refreshHandler(t)
	addRefreshSession(t, st, state.Session{Name: "s1", Agent: "ghost", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPAgentUse("ghost", "alpha", true) })
	refresh, ok := errors.AsType[*MCPRefreshError](err)
	if !ok {
		t.Fatalf("ChangeMCPUse = %v, want an MCPRefreshError", err)
	}
	if refresh.Session != "s1" {
		t.Fatalf("refresh error names %q, want s1", refresh.Session)
	}
	agentUses, _ := st.MCPUseSnapshot()
	if _, declared := agentUses["ghost"]; declared {
		t.Fatalf("agent sets = %v, want the ghost agent back without a declared set", agentUses)
	}
}

func TestChangeMCPUseGivesBackTheDefaultSetAsItWas(t *testing.T) {
	h, st := refreshHandler(t)
	h.SetHosts(&fakeHosts{name: "far", mcpFailOnce: io.ErrUnexpectedEOF})
	if err := st.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if _, defaults := st.MCPUseSnapshot(); !slices.Equal(defaults, []string{"beta"}) {
		t.Fatalf("default set = %v, want beta as it was before the change", defaults)
	}
}

func TestChangeMCPUseGivesBackTheSessionCutAsItWas(t *testing.T) {
	h, st := refreshHandler(t)
	h.SetHosts(&fakeHosts{name: "far", mcpFailOnce: io.ErrUnexpectedEOF})
	if err := st.SetMCPDefaultUse("alpha", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := st.SetSessionMCPCut("s1", "beta", true); err != nil {
		t.Fatal(err)
	}
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetSessionMCPCut("s1", "alpha", true) })
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	sess, found := st.FindSession("s1")
	if !found || !slices.Equal(sess.MCPOff, []string{"beta"}) {
		t.Fatalf("session cut = %v, want beta as it was before the change", sess.MCPOff)
	}
}

func TestChangeMCPUseRegeneratesAgainAfterTheRevert(t *testing.T) {
	h, st := refreshHandler(t)
	hosts := &fakeHosts{name: "far", mcpFailOnce: io.ErrUnexpectedEOF}
	h.SetHosts(hosts)
	if err := st.SetMCPDefaultUse("alpha", true); err != nil {
		t.Fatal(err)
	}
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", false) })
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if hosts.mcpAttempts != 2 {
		t.Fatalf("regeneration attempts = %d, want one before the revert and one after it", hosts.mcpAttempts)
	}
}

type trackedMCPHosts struct {
	*fakeHosts

	track    sync.Mutex
	inFlight int
	peak     int
}

func (t *trackedMCPHosts) MaterializeMCP(ctx context.Context, name string, selection agent.MCPSelection, worktreePath string) error {
	t.enter()
	defer t.leave()
	time.Sleep(10 * time.Millisecond)
	return t.fakeHosts.MaterializeMCP(ctx, name, selection, worktreePath)
}

func (t *trackedMCPHosts) enter() {
	t.track.Lock()
	defer t.track.Unlock()
	t.inFlight++
	t.peak = max(t.peak, t.inFlight)
}

func (t *trackedMCPHosts) leave() {
	t.track.Lock()
	defer t.track.Unlock()
	t.inFlight--
}

func TestMCPRegenerationsOfOneManagerRunOneAtATime(t *testing.T) {
	h, st := refreshHandler(t)
	hosts := &trackedMCPHosts{fakeHosts: &fakeHosts{name: "far"}}
	h.SetHosts(hosts)
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	addRefreshSession(t, st, state.Session{Name: "s2", Host: "far", Worktree: t.TempDir()})
	var refreshErr, changeErr error
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		refreshErr = h.RefreshMCP(t.Context(), "s1")
	}()
	go func() {
		defer group.Done()
		changeErr = h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	}()
	group.Wait()
	if refreshErr != nil || changeErr != nil {
		t.Fatalf("RefreshMCP = %v, ChangeMCPUse = %v, want both to succeed", refreshErr, changeErr)
	}
	if hosts.peak != 1 {
		t.Fatalf("peak of concurrent MCP writes = %d, want 1", hosts.peak)
	}
}

func settingsDocument(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document
}
