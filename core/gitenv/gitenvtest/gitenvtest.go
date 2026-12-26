// Package gitenvtest builds throwaway repositories for tests of the code that runs git.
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
	"strconv"
	"strings"
	"syscall"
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

// Git runs git in dir with the inherited steering variables removed, the global configuration set by IsolateGlobalConfig or none by default, and no system configuration, and returns its trimmed stdout.
func Git(tb testing.TB, dir string, args ...string) string {
	tb.Helper()
	cmd := exec.CommandContext(context.Background(), "git")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = dir
	cmd.Env = IsolatedEnv(tb)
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

const globalConfigVariable = "HERRSCHER_GITENVTEST_GLOBAL_CONFIG"

// IsolatedEnv returns the inherited environment without steering or program variables, with HOME and XDG_CONFIG_HOME in an empty directory of tb, the global configuration set by IsolateGlobalConfig or none by default, and no system configuration.
func IsolatedEnv(tb testing.TB) []string {
	tb.Helper()
	home := tb.TempDir()
	inherited := slices.DeleteFunc(gitenv.Environ(), namesProgram)
	return append(inherited, "HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_GLOBAL="+isolatedGlobalConfig(), "GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1")
}

func isolatedGlobalConfig() string {
	if path := os.Getenv(globalConfigVariable); path != "" {
		return path
	}
	return os.DevNull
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
	isolate(tb, freshConfig(tb, content))
}

// IsolateSystemConfig is IsolateConfig with the system git configuration read from a fresh file holding content.
func IsolateSystemConfig(tb testing.TB, content string) {
	tb.Helper()
	IsolateConfig(tb)
	tb.Setenv("GIT_CONFIG_SYSTEM", freshConfig(tb, content))
	tb.Setenv("GIT_CONFIG_NOSYSTEM", "0")
}

func freshConfig(tb testing.TB, content string) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "gitconfig")
	if err := os.WriteFile(path, []byte(content), configFileMode); err != nil {
		tb.Fatal(err)
	}
	return path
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
	tb.Setenv("XDG_CONFIG_HOME", tb.TempDir())
	tb.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	tb.Setenv(globalConfigVariable, globalConfig)
	tb.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	tb.Setenv("LC_ALL", "C")
}

const homeDirPrefix = "gitenvtest-home-"

var errGoEnvOutput = errors.New("go env printed an unexpected number of lines")

// RunMain runs the tests of a package with HOME and XDG_CONFIG_HOME pointing at a fresh directory removed afterwards, and returns the exit code.
func RunMain(m *testing.M) int {
	removeStaleHomes()
	home, err := os.MkdirTemp("", homeDirPrefix+strconv.Itoa(os.Getpid())+"-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	code := 1
	if err := PinGoCaches(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else if err := errors.Join(os.Setenv("HOME", home), os.Setenv("XDG_CONFIG_HOME", home)); err != nil {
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

// PinGoCaches sets each of GOMODCACHE and GOCACHE that is not already set to the directory go resolves for it now, so a HOME changed afterwards leaves the caches where they were.
func PinGoCaches() error {
	dirs, err := unsetGoCaches()
	if err != nil {
		return err
	}
	var errs []error
	for name, dir := range dirs {
		errs = append(errs, os.Setenv(name, dir))
	}
	return errors.Join(errs...)
}

// IsolateGoCaches is PinGoCaches for the rest of tb.
func IsolateGoCaches(tb testing.TB) {
	tb.Helper()
	dirs, err := unsetGoCaches()
	if err != nil {
		tb.Fatal(err)
	}
	for name, dir := range dirs {
		tb.Setenv(name, dir)
	}
}

func unsetGoCaches() (map[string]string, error) {
	names := []string{"GOMODCACHE", "GOCACHE"}
	dirs := make(map[string]string)
	if !slices.ContainsFunc(names, isUnset) {
		return dirs, nil
	}
	out, err := exec.CommandContext(context.Background(), "go", "env", "GOMODCACHE", "GOCACHE").Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != len(names) {
		return nil, fmt.Errorf("go env: %w", errGoEnvOutput)
	}
	for position, name := range names {
		if isUnset(name) {
			dirs[name] = strings.TrimSpace(lines[position])
		}
	}
	return dirs, nil
}

func isUnset(name string) bool {
	return os.Getenv(name) == ""
}

func removeStaleHomes() {
	tempDir := os.TempDir()
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	for _, entry := range entries {
		pid, owned := homeOwner(entry.Name())
		if !owned || processAlive(pid) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(tempDir, entry.Name())); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

func homeOwner(name string) (int, bool) {
	rest, found := strings.CutPrefix(name, homeDirPrefix)
	if !found {
		return 0, false
	}
	pidText, _, found := strings.Cut(rest, "-")
	if !found {
		return 0, false
	}
	pid, err := strconv.Atoi(pidText)
	return pid, err == nil
}

func processAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	signalErr := process.Signal(syscall.Signal(0))
	return !errors.Is(signalErr, syscall.ESRCH) && !errors.Is(signalErr, os.ErrProcessDone)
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

// WithoutChosenSSH makes git run for tb as for an operator who chose no ssh: no GIT_SSH_COMMAND, no GIT_SSH, and no configuration of the machine.
func WithoutChosenSSH(tb testing.TB) {
	tb.Helper()
	IsolateConfig(tb)
	for _, variable := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		tb.Setenv(variable, "")
		if err := os.Unsetenv(variable); err != nil {
			tb.Fatal(err)
		}
	}
}
