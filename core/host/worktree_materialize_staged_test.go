package host

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestRemoteMaterializeRefusesAProviderFileTheRepositoryTracks(t *testing.T) {
	dst := t.TempDir()
	const committed = `{"mcpServers":{"committed":{"command":"x"}}}`
	git := func(args ...string) {
		t.Helper()
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", dst}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	declareWorkspaceBackend(t)
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(committed), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", backendfixture.WorkspaceFile)
	git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	err := materializeStaged(t, dst)
	if tracked, ok := errors.AsType[*agent.TrackedFileError](err); !ok || tracked.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a tracked file = %v, want TrackedFileError for .mcp.json", err)
	}
	if got := readHostFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != committed {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestRemoteMaterializeRefusesAFileWithoutAFootprint(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	const hand = `{"mcpServers":{"mine":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	err := materializeStaged(t, dst)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a file Herrscher never wrote = %v, want ForeignFileError for .mcp.json", err)
	}
	if got := readHostFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != hand {
		t.Fatalf("the file Herrscher never wrote was overwritten: %s", got)
	}
}

func materializeStaged(t *testing.T, dst string) error {
	t.Helper()
	declareWorkspaceBackend(t)
	a, err := agent.NewStore(t.TempDir()).Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.Backend = backendfixture.Kind
	a.MCPSource = noMCPRegistry()
	payload, err := stageAgentTar(t.Context(), clitext.NewMessages(), agent.Workspaces{}, a, dst, "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, copyErr := io.Copy(w, payload)
		obs.LogCleanup(copyErr)
		obs.LogCleanup(w.Close())
	}()
	old := os.Stdin
	os.Stdin = r
	defer func() {
		os.Stdin = old
		obs.LogCleanup(r.Close())
	}()
	return RunWorktree(t.Context(), clitext.NewMessages(), []string{"materialize", "--worktree", dst})
}

func readHostFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func noMCPRegistry() agent.MCPSource {
	return func() ([]agent.MCPServer, error) { return nil, nil }
}
