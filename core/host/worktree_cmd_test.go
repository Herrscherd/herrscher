package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func tempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, argv := range [][]string{
		{"git", "init", "-q", "-b", "main"},
		{"git", "config", "user.email", "t@example.test"},
		{"git", "config", "user.name", "t"},
		{"git", "commit", "-q", "--allow-empty", "-m", "root"},
	} {
		cmd := gitenv.Command(t.Context(), argv[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", argv, err, out)
		}
	}
	return dir
}

func captureStdout(t *testing.T, f func() error) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	ferr := f()
	os.Stdout = old
	obs.LogCleanup(w.Close())
	var buf bytes.Buffer
	_, readErr := buf.ReadFrom(r)
	obs.LogCleanup(readErr)
	if ferr != nil {
		t.Fatalf("run: %v (printed %q)", ferr, buf.String())
	}
	return buf.String()
}

func TestWorktreeVerbCreatesAndRemoves(t *testing.T) {
	repo := tempRepo(t)
	ctx := context.Background()

	out := captureStdout(t, func() error {
		return RunWorktree(ctx, clitext.NewMessages(), clitext.NewMessages(), []string{"pre-existing", "--repo", repo, "--name", "s1", "--instance", "inst"})
	})
	var pre struct {
		PreExisting bool `json:"preExisting"`
	}
	if err := json.Unmarshal([]byte(out), &pre); err != nil {
		t.Fatalf("pre-existing output %q: %v", out, err)
	}
	if pre.PreExisting {
		t.Fatal("a fresh repo cannot have a pre-existing worktree")
	}

	out = captureStdout(t, func() error {
		return RunWorktree(ctx, clitext.NewMessages(), clitext.NewMessages(), []string{"create", "--repo", repo, "--name", "s1", "--instance", "inst"})
	})
	var made struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(out), &made); err != nil {
		t.Fatalf("create output %q: %v", out, err)
	}
	want := filepath.Join(repo, ".herrscher-sessions", "inst", "s1")
	if made.Path != want {
		t.Fatalf("path = %q, want %q", made.Path, want)
	}
	if _, err := os.Stat(made.Path); err != nil {
		t.Fatalf("worktree not on disk: %v", err)
	}

	out = captureStdout(t, func() error {
		return RunWorktree(ctx, clitext.NewMessages(), clitext.NewMessages(), []string{"remove", "--repo", repo, "--name", "s1", "--instance", "inst", "--force"})
	})
	var gone struct {
		Removed bool `json:"removed"`
	}
	if err := json.Unmarshal([]byte(out), &gone); err != nil {
		t.Fatalf("remove output %q: %v", out, err)
	}
	if !gone.Removed {
		t.Fatal("remove reported nothing removed")
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("worktree still there: %v", err)
	}
}

func TestWorktreeVerbRejectsAnUnknownSubcommand(t *testing.T) {
	if err := RunWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), []string{"frobnicate", "--repo", "/x", "--name", "s"}); err == nil {
		t.Fatal("want an error for an unknown subcommand")
	}
}

func TestWorktreeVerbNeedsASubcommand(t *testing.T) {
	if err := RunWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), nil); err == nil {
		t.Fatal("want an error with no subcommand")
	}
}

func TestWorktreeVerbMaterializesFromStdin(t *testing.T) {
	declareWorkspaceBackend(t)
	store := agent.NewStore(t.TempDir())
	a, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = noMCPRegistry()
	a.Backend = "banyan"
	dst := t.TempDir()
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
	defer func() { os.Stdin = old }()

	out := captureStdout(t, func() error {
		return RunWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), []string{"materialize", "--worktree", dst})
	})
	if !strings.Contains(out, `"materialized":true`) {
		t.Fatalf("output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dst, backendfixture.WorkspaceFile)); err != nil {
		t.Fatalf("%s not extracted: %v", backendfixture.WorkspaceFile, err)
	}
}

func TestWorktreeVerbRefusesAnEmptyOrInvalidInstance(t *testing.T) {
	repo := tempRepo(t)
	for _, instance := range []string{"", "../x"} {
		err := RunWorktree(t.Context(), clitext.NewMessages(), clitext.NewMessages(), []string{"create", "--repo", repo, "--name", "s1", "--instance", instance})
		if _, ok := errors.AsType[*worktreeInstanceError](err); !ok || !strings.Contains(err.Error(), "--instance "+strconv.Quote(instance)) {
			t.Fatalf("instance %q: err = %v, want the localized invalid instance refusal", instance, err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(repo, ".herrscher-sessions")); err == nil {
		t.Fatalf("a refused create left %v in the repository", entries)
	}
}
