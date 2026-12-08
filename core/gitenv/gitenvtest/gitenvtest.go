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
func NewRepo(tb testing.TB, branch string) string {
	tb.Helper()
	dir := tb.TempDir()
	Git(tb, dir, "init", "-q", "-b", branch)
	Git(tb, dir, "config", "user.name", "fixture")
	Git(tb, dir, "config", "user.email", "fixture@example.invalid")
	Git(tb, dir, "commit", "-q", "--allow-empty", "-m", branch)
	return dir
}

// Git runs git in dir under gitenv.Command and returns its trimmed stdout.
func Git(tb testing.TB, dir string, args ...string) string {
	tb.Helper()
	out, err := gitenv.Command(context.Background(), append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		tb.Fatalf("git %s in %s: %v", strings.Join(args, " "), dir, err)
	}
	return strings.TrimSpace(string(out))
}

// PointInheritedGitDirAt sets GIT_DIR to the git directory of repo, as a process launched from inside repo inherits it.
func PointInheritedGitDirAt(tb testing.TB, repo string) {
	tb.Helper()
	tb.Setenv("GIT_DIR", filepath.Join(repo, ".git"))
}
