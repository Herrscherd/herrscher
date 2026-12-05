package manager

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

func TestRefreshMCPWritesTheAutoApprovalOfAnAgentlessSession(t *testing.T) {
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
	settings := readSettings(t, filepath.Join(wt, ".claude", "settings.json"))
	if !strings.Contains(settings, `"enableAllProjectMcpServers": true`) {
		t.Fatalf(".claude/settings.json of an agentless session = %s, want the auto approval of its project servers", settings)
	}
}

func TestRefreshMCPOfAnUnknownSessionFails(t *testing.T) {
	h, _ := refreshHandler(t)
	if err := h.RefreshMCP(t.Context(), "ghost"); !errors.Is(err, errNoSuchSession) {
		t.Fatalf("RefreshMCP = %v, want errNoSuchSession", err)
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
	err := h.ChangeMCPUse(t.Context(),
		func() error { return st.SetMCPAgentUse("roblox", "alpha", false) },
		func() error { return st.SetMCPAgentUse("roblox", "alpha", true) },
	)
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
	err := h.ChangeMCPUse(t.Context(),
		func() error { return st.SetMCPAgentUse("ghost", "alpha", true) },
		func() error { return st.SetMCPAgentUse("ghost", "alpha", false) },
	)
	refresh, ok := errors.AsType[*MCPRefreshError](err)
	if !ok {
		t.Fatalf("ChangeMCPUse = %v, want an MCPRefreshError", err)
	}
	if refresh.Session != "s1" {
		t.Fatalf("refresh error names %q, want s1", refresh.Session)
	}
	agentUses, _ := st.MCPUseSnapshot()
	if slices.Contains(agentUses["ghost"], "alpha") {
		t.Fatalf("agent sets = %v, want the change reverted", agentUses)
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
	err := h.ChangeMCPUse(t.Context(),
		func() error { return st.SetMCPDefaultUse("alpha", false) },
		func() error { return st.SetMCPDefaultUse("alpha", true) },
	)
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if hosts.mcpAttempts != 2 {
		t.Fatalf("regeneration attempts = %d, want one before the revert and one after it", hosts.mcpAttempts)
	}
}

func readSettings(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
