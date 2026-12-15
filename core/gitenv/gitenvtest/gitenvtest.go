// Package gitenvtest builds throwaway repositories for tests that check git ignores inherited GIT_ variables.
package gitenvtest

import (
	"context"
	"os"
	"os/exec"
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

// Git runs git in dir with the inherited steering variables removed and no global or system configuration, and returns its trimmed stdout.
func Git(tb testing.TB, dir string, args ...string) string {
	tb.Helper()
	cmd := exec.CommandContext(context.Background(), "git")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = dir
	cmd.Env = append(gitenv.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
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

// IsolateConfig points HOME at a fresh directory, drops the global and system git configuration and forces the C locale for the rest of tb.
func IsolateConfig(tb testing.TB) {
	tb.Helper()
	tb.Setenv("HOME", tb.TempDir())
	tb.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	tb.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	tb.Setenv("LC_ALL", "C")
}

// HasVariable reports whether env sets the variable name, compared without regard to case.
func HasVariable(env []string, name string) bool {
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}
