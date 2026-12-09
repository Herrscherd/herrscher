package gitenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerbsThatReadTheWorktreeOrRunTheRepoCommandsAreScanned(t *testing.T) {
	cases := []struct {
		words []string
		want  bool
	}{
		{[]string{"status"}, true},
		{[]string{"archive", "HEAD"}, true},
		{[]string{"blame", "f.txt"}, true},
		{[]string{"merge", "side"}, true},
		{[]string{"pull", "--ff-only"}, true},
		{[]string{"cat-file", "--filters", "HEAD:f.txt"}, true},
		{[]string{"worktree", "add", "x"}, true},
		{[]string{"worktree", "list"}, false},
		{[]string{"worktree", "prune"}, false},
		{[]string{"worktree", "remove", "x"}, true},
		{[]string{"worktree", "lock", "x"}, true},
		{[]string{"worktree", "move", "x", "y"}, true},
		{[]string{"worktree"}, true},
		{[]string{"rev-parse", "HEAD"}, false},
		{[]string{"symbolic-ref", "HEAD"}, false},
		{[]string{"config", "--get", "user.name"}, false},
		{[]string{"for-each-ref"}, false},
		{[]string{"show-ref"}, false},
		{[]string{"remote", "get-url", "origin"}, false},
		{[]string{"ls-remote", "origin"}, false},
		{[]string{"fetch"}, false},
		{[]string{"push"}, false},
		{[]string{"branch", "--list"}, false},
		{[]string{"tag"}, true},
		{[]string{"init"}, false},
		{[]string{"clone", "a", "b"}, false},
		{[]string{"version"}, false},
	}
	for _, tc := range cases {
		if got := runsConfiguredCommands(tc.words); got != tc.want {
			t.Errorf("runsConfiguredCommands(%q) = %v, want %v", tc.words, got, tc.want)
		}
	}
}

func TestCommandIsNotStartedWhenTheRepositoryConfigCannotBeRead(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.cfg")
	if err := os.WriteFile(broken, []byte("[filter \"trap\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", broken)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cmd := CommandIn(t.Context(), t.TempDir(), "status")
	if cmd.Err == nil {
		t.Fatal("a command whose repository config cannot be read was built without an error")
	}
	if err := cmd.Run(); err == nil {
		t.Fatal("Run succeeded for a command whose repository config cannot be read")
	}
	if cmd.Process != nil {
		t.Fatal("git was started although its repository config cannot be read")
	}
}
