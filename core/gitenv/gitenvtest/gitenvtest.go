// Package gitenvtest builds throwaway repositories for tests that check git ignores inherited GIT_ variables.
package gitenvtest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	cmd.Env = IsolatedEnv()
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

const configFileMode fs.FileMode = 0o600

// IsolatedEnv returns the inherited environment without steering or program variables, with no global or system git configuration.
func IsolatedEnv() []string {
	inherited := slices.DeleteFunc(gitenv.Environ(), namesProgram)
	return append(inherited, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
}

func namesProgram(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return slices.ContainsFunc(gitenv.ProgramEnvironmentVariables(), func(program string) bool {
		return strings.EqualFold(program, name)
	})
}

// IsolateConfig points HOME at a fresh directory, drops the global and system git configuration and forces the C locale for the rest of tb.
func IsolateConfig(tb testing.TB) {
	tb.Helper()
	isolate(tb, os.DevNull)
}

// IsolateGlobalConfig is IsolateConfig with the global git configuration read from a fresh file holding content, which may be empty.
func IsolateGlobalConfig(tb testing.TB, content string) {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "gitconfig")
	if err := os.WriteFile(path, []byte(content), configFileMode); err != nil {
		tb.Fatal(err)
	}
	isolate(tb, path)
}

// IsolateIdentity sets the author and committer name and email for the rest of tb.
func IsolateIdentity(tb testing.TB, name, email string) {
	tb.Helper()
	tb.Setenv("GIT_AUTHOR_NAME", name)
	tb.Setenv("GIT_AUTHOR_EMAIL", email)
	tb.Setenv("GIT_COMMITTER_NAME", name)
	tb.Setenv("GIT_COMMITTER_EMAIL", email)
}

func isolate(tb testing.TB, globalConfig string) {
	tb.Helper()
	tb.Setenv("HOME", tb.TempDir())
	tb.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	tb.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	tb.Setenv("LC_ALL", "C")
}

// RunMain runs the tests of a package with HOME and XDG_CONFIG_HOME pointing at a fresh directory removed afterwards, and returns the exit code.
func RunMain(m *testing.M) int {
	home, err := os.MkdirTemp("", "gitenvtest-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	code := 1
	if err := errors.Join(os.Setenv("HOME", home), os.Setenv("XDG_CONFIG_HOME", home)); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return code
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
