package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestRefreshMCPAsksTheOperatorThroughTheProductionWiring(t *testing.T) {
	declareWorkspaceBackend(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "state.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan"}
	reg, deps, err := buildTestRegistry(ctx, options, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	wt := trackedWorktree(t, backendfixture.WorkspaceFile, `{"mcpServers":{"committed":{"command":"x"}}}`)
	if err = st.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	if err = st.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatalf("SetMCPDefaultUse: %v", err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Worktree: wt, Vendor: "banyan"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	refreshed := make(chan error, 1)
	go func() {
		refreshed <- deps.handler.RefreshMCP(ctx, "s1")
	}()
	id := awaitPendingLive(t, approvalTab, 1)[0].ID
	if _, err = dispatchText(ctx, reg, []string{"approve", "allow", id}); err != nil {
		t.Fatalf("allow: %v", err)
	}
	if err = <-refreshed; err != nil {
		t.Fatalf("RefreshMCP after the operator allowed the write = %v", err)
	}
	written, err := os.ReadFile(filepath.Join(wt, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), "docs") {
		t.Fatalf(".mcp.json was not regenerated from the registry: %s", written)
	}
}

func trackedWorktree(t *testing.T, rel, content string) string {
	t.Helper()
	wt := t.TempDir()
	if err := os.WriteFile(filepath.Join(wt, rel), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, wt, "init", "-q")
	gitenvtest.Git(t, wt, "add", rel)
	gitenvtest.Git(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	return wt
}
