package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestJSONStringInnerEscapes(t *testing.T) {
	cases := map[string]string{
		`/home/me/wt`:    `/home/me/wt`,
		`C:\Users\me\wt`: `C:\\Users\\me\\wt`,
		`C:\a\b"c`:       `C:\\a\\b\"c`,
		"/tab\tpath":     `/tab\tpath`,
	}
	for in, want := range cases {
		if got := jsonStringInner(in); got != want {
			t.Errorf("jsonStringInner(%q) = %q, want %q", in, got, want)
		}
		var out string
		if err := json.Unmarshal([]byte(`"`+jsonStringInner(in)+`"`), &out); err != nil || out != in {
			t.Errorf("round-trip %q: got %q err=%v", in, out, err)
		}
	}
}

func TestMaterializeMissingHomeErrors(t *testing.T) {
	a := fixtureAgent(Agent{Name: "ghost", Home: filepath.Join(t.TempDir(), "ghost")})
	if err := (Workspaces{}).Materialize(t.Context(), a, t.TempDir(), testHerrscherBin); err == nil {
		t.Fatal("expected error materializing an agent with no home files")
	}
}

func TestMaterializeKeepsFreshSessionWorktreeClean(t *testing.T) {
	worktree := sessionWorktree(t)
	store := NewStore(t.TempDir())
	a, err := store.Create(CreateSpec{Name: "roblox", Soul: "PERSONA"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = neubloxSource()
	a = fixtureAgent(a)
	if err = (Workspaces{}).Materialize(t.Context(), a, worktree, testHerrscherBin); err != nil {
		t.Fatal(err)
	}

	status, err := gitenv.Command(t.Context(), "-C", worktree, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, status)
	}
	if len(status) != 0 {
		t.Fatalf("fresh materialized worktree is dirty:\n%s", status)
	}
	for _, path := range []string{fixtureFile, ".herrscher/skills/x/SKILL.md"} {
		if out, ignoreErr := gitenv.Command(t.Context(), "-C", worktree, "check-ignore", "--quiet", "--", path).CombinedOutput(); ignoreErr != nil {
			t.Fatalf("%s is not locally ignored: %v\n%s", path, ignoreErr, out)
		}
	}
	if _, err = os.Stat(filepath.Join(worktree, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("materialization must not create or modify project .gitignore: %v", err)
	}

	if err = os.WriteFile(filepath.Join(worktree, "user.txt"), []byte("user work"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, err = gitenv.Command(t.Context(), "-C", worktree, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatalf("git status after user file: %v\n%s", err, status)
	}
	if !strings.Contains(string(status), "user.txt") {
		t.Fatalf("non-owned user file must remain dirty:\n%s", status)
	}
}

func sessionWorktree(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "--allow-empty", "-m", "init"},
	} {
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	worktree := filepath.Join(t.TempDir(), "session")
	if out, err := gitenv.Command(t.Context(), "-C", repo, "worktree", "add", "-b", "session/test", worktree).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	return worktree
}

func neubloxSource() MCPSource {
	return sourceOf(MCPServer{Name: "neublox", Type: TransportStdio, Command: "neublox", Args: []string{"serve", "--project", worktreeToken}})
}
