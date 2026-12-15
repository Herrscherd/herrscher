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
	env := IsolatedEnv()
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
	env := IsolatedEnv()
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
