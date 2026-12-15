package gitenv_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSubmoduleUpdateModeIsTheLastOneGitReads(t *testing.T) {
	const key = "submodule.sub.update"
	gitenvtest.IsolateGlobalConfig(t, "[submodule \"sub\"]\n\tupdate = checkout\n\tupdate = rebase\n")
	repo := t.TempDir()
	gitenvtest.Git(t, repo, "init", "-q")
	gitenvtest.Git(t, repo, "config", key, "!touch marker")
	want := gitGlobalValue(t, key)
	cmd := gitenv.CommandIn(t.Context(), repo, "status")
	if cmd.Err != nil {
		t.Fatal(cmd.Err)
	}
	if got := configPairsFor(cmd.Env, key); !slices.Equal(got, []string{want}) {
		t.Fatalf("command sets %v for %s, want the mode git reads from the global configuration: %q", got, key, want)
	}
}

func gitGlobalValue(t *testing.T, key string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "config", "--global", "--get", key).Output()
	if err != nil {
		t.Fatalf("git config --global --get %s: %v", key, err)
	}
	return strings.TrimSpace(string(out))
}

func configPairsFor(env []string, key string) []string {
	names := make(map[string]string)
	values := make(map[string]string)
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		if index, found := strings.CutPrefix(name, "GIT_CONFIG_KEY_"); found {
			names[index] = value
		}
		if index, found := strings.CutPrefix(name, "GIT_CONFIG_VALUE_"); found {
			values[index] = value
		}
	}
	var got []string
	for index, name := range names {
		if name == key {
			got = append(got, values[index])
		}
	}
	return got
}
