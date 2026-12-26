package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/session/home"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestRecreatingAHandEditedSessionWritesTheRegistryAgain(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	worktreeDir := t.TempDir()
	wt.path = worktreeDir
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "cedar"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMCPServers([]mcp.Record{{Name: "neublox", Transport: agent.TransportStdio, Command: "neublox", Status: mcp.StatusPending}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMCPAgentUse("roblox", "neublox", true); err != nil {
		t.Fatal(err)
	}
	ctx := localCtx()
	if _, err := h.sessionCreateRun(ctx, args("name", "demo", "agent", "roblox")); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(worktreeDir, backendfixture.WorkspaceFile)
	if err := os.WriteFile(workspace, []byte(`{"mcpServers":{"mine":{"command":"mine-bin"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCloseRun(ctx, args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(ctx, args("name", "demo", "agent", "roblox")); err != nil {
		t.Fatalf("recreate the session after the remedy: %v", err)
	}
	written, err := os.ReadFile(workspace)
	if err != nil {
		t.Fatalf("read .mcp.json after the recreation: %v", err)
	}
	if !strings.Contains(string(written), `"neublox"`) {
		t.Fatalf(".mcp.json after the recreation lacks the registry server:\n%s", written)
	}
	if strings.Contains(string(written), `"mine"`) {
		t.Fatalf(".mcp.json after the recreation kept the hand edit:\n%s", written)
	}
}
