package gitenvtest

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestIsolatedEnvDropsTheProgramsGitWouldRun(t *testing.T) {
	for _, name := range gitenv.ProgramEnvironmentVariables() {
		t.Setenv(name, "inherited")
	}
	env := IsolatedEnv(t)
	for _, name := range gitenv.ProgramEnvironmentVariables() {
		if HasVariable(env, name) {
			t.Fatalf("IsolatedEnv keeps %s from the inherited environment", name)
		}
	}
}

func TestGitReadsTheGlobalConfigIsolateGlobalConfigWrote(t *testing.T) {
	IsolateGlobalConfig(t, "[user]\n\tname = Fixture Global\n")
	if got := Git(t, t.TempDir(), "config", "--global", "user.name"); got != "Fixture Global" {
		t.Fatalf("Git read user.name = %q, want the global configuration IsolateGlobalConfig wrote", got)
	}
}

func TestIsolatedEnvWithoutIsolationHasNoGlobalConfig(t *testing.T) {
	env := IsolatedEnv(t)
	if got := lastValue(env, "GIT_CONFIG_GLOBAL"); got != os.DevNull {
		t.Fatalf("IsolatedEnv sets GIT_CONFIG_GLOBAL = %q, want %s", got, os.DevNull)
	}
}

func lastValue(env []string, name string) string {
	value := ""
	for _, entry := range env {
		key, val, _ := strings.Cut(entry, "=")
		if key == name {
			value = val
		}
	}
	return value
}

func TestIsolateConfigHidesTheHomeConfiguration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = hostile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	IsolateConfig(t)
	if err := os.Unsetenv("GIT_CONFIG_GLOBAL"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if dir, err := os.UserHomeDir(); err != nil || dir == home {
		t.Fatalf("UserHomeDir = %q, %v: want a directory other than the original home", dir, err)
	}
	out, err := exec.CommandContext(t.Context(), "git", "config", "--global", "user.name").Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "" {
		t.Fatalf("git read the original home's configuration: user.name = %q", got)
	}
}

func TestIsolatedEnvDisablesTheSystemAttributes(t *testing.T) {
	if got := lastValue(IsolatedEnv(t), "GIT_ATTR_NOSYSTEM"); got != "1" {
		t.Fatalf("IsolatedEnv sets GIT_ATTR_NOSYSTEM = %q, want 1", got)
	}
}

func TestIsolateConfigIsolatesXDGConfigHome(t *testing.T) {
	xdg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(xdg, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xdg, "git", "ignore"), []byte("hidden.txt\n"), configFileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", xdg)
	IsolateConfig(t)
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "hidden.txt"), []byte("visible\n"), configFileMode); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "git", "init", "-q")
	cmd.Dir = repo
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	status := exec.CommandContext(t.Context(), "git", "status", "--porcelain", "--untracked-files=all")
	status.Dir = repo
	out, err := status.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "?? hidden.txt") {
		t.Fatalf("the XDG ignore file of the host hid hidden.txt from git status: %q", out)
	}
}

func TestGlobalIgnoreFileHasNoEffect(t *testing.T) {
	host := t.TempDir()
	if err := os.MkdirAll(filepath.Join(host, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(host, "git", "ignore"), []byte("hidden.txt\n"), configFileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", host)
	t.Setenv("XDG_CONFIG_HOME", host)
	repo := NewRepo(t, "main")
	if err := os.WriteFile(filepath.Join(repo, "hidden.txt"), []byte("visible\n"), configFileMode); err != nil {
		t.Fatal(err)
	}
	if got := Git(t, repo, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(got, "?? hidden.txt") {
		t.Fatalf("the host's global ignore file hid hidden.txt from git status: %q", got)
	}
}

func TestRemoveStaleHomesDropsDeadOwnersAndKeepsLiveOnes(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dead := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^$")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	deadHome := filepath.Join(os.TempDir(), homeDirPrefix+strconv.Itoa(dead.Process.Pid)+"-x")
	liveHome := filepath.Join(os.TempDir(), homeDirPrefix+strconv.Itoa(os.Getpid())+"-x")
	for _, dir := range []string{deadHome, liveHome} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	removeStaleHomes()
	if _, err := os.Stat(deadHome); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stale home of dead pid %d still exists (stat err %v)", dead.Process.Pid, err)
	}
	if _, err := os.Stat(liveHome); err != nil {
		t.Fatalf("home of live pid %d was removed: %v", os.Getpid(), err)
	}
}
