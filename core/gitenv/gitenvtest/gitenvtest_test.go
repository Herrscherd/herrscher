package gitenvtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
