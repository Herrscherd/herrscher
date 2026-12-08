// Package gitenvtest builds throwaway repositories for tests that check git ignores inherited GIT_ variables.
package gitenvtest

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

// NewRepo creates a repository whose only commit lies on branch, in a fresh temporary directory, and returns its path.
func NewRepo(t *testing.T, branch string) string {
	t.Helper()
	dir := t.TempDir()
	Git(t, dir, "init", "-q", "-b", branch)
	Git(t, dir, "config", "user.name", "fixture")
	Git(t, dir, "config", "user.email", "fixture@example.invalid")
	Git(t, dir, "commit", "-q", "--allow-empty", "-m", branch)
	return dir
}

// Git runs git in dir under gitenv.Command and returns its trimmed stdout.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitenv.Command(context.Background(), append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %s in %s: %v", strings.Join(args, " "), dir, err)
	}
	return strings.TrimSpace(string(out))
}

// PointInheritedGitDirAt sets GIT_DIR to the git directory of repo, as a process launched from inside repo inherits it.
func PointInheritedGitDirAt(t *testing.T, repo string) {
	t.Helper()
	t.Setenv("GIT_DIR", filepath.Join(repo, ".git"))
}
