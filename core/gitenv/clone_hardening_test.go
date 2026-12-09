package gitenv_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestCloneRefusesTheRecurseSubmodulesOption(t *testing.T) {
	isolateGitConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	for _, option := range []string{"--recurse-submodules", "--recurse-submodules=on-demand", "--recursive"} {
		t.Run(option, func(t *testing.T) {
			requireRefusal(t, gitenv.Command(t.Context(), "clone", option, origin, filepath.Join(t.TempDir(), "clone")), option)
		})
	}
}

func TestCloneRefusesAConfigOptionThatSetsAHookPath(t *testing.T) {
	isolateGitConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	marker := filepath.Join(t.TempDir(), "fired")
	hooks := hooksWithHook(t, "post-checkout", marker)
	cases := []struct {
		name string
		argv func(dst string) []string
	}{
		{"short option", func(dst string) []string {
			return []string{"clone", "-c", "core.hooksPath=" + hooks, origin, dst}
		}},
		{"short option attached", func(dst string) []string {
			return []string{"clone", "-ccore.hooksPath=" + hooks, origin, dst}
		}},
		{"short option clustered", func(dst string) []string {
			return []string{"clone", "-qc", "core.hooksPath=" + hooks, origin, dst}
		}},
		{"long option, value apart", func(dst string) []string {
			return []string{"clone", "--config", "core.hooksPath=" + hooks, origin, dst}
		}},
		{"long option, value joined", func(dst string) []string {
			return []string{"clone", "--config=core.hooksPath=" + hooks, origin, dst}
		}},
		{"global option before the verb", func(dst string) []string {
			return []string{"-c", "core.hooksPath=" + hooks, "clone", origin, dst}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireRefusal(t, gitenv.Command(t.Context(), tc.argv(filepath.Join(t.TempDir(), "clone"))...), "core.hooksPath")
		})
	}
	if fired(marker) {
		t.Fatal("a refused clone still ran the hook its option set")
	}
}

func TestCloneKeepsAConfigOptionThatSetsNoTransportKey(t *testing.T) {
	isolateGitConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := gitenv.Command(t.Context(), "clone", "-q", "-c", "user.name=fixture", origin, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone with a non-transport -c: %v\n%s", err, out)
	}
	if got := gitenvtest.Git(t, clone, "config", "--local", "user.name"); got != "fixture" {
		t.Fatalf("user.name of the clone is %q, want the -c value", got)
	}
}

func TestCloneSwitchesOffSubmoduleRecursion(t *testing.T) {
	isolateGitConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	cmd := gitenv.Command(t.Context(), "clone", origin, filepath.Join(t.TempDir(), "clone"))
	for _, key := range []string{"submodule.recurse", "fetch.recurseSubmodules", "push.recurseSubmodules"} {
		if !setsOverride(cmd.Env, key, "false") {
			t.Fatalf("clone does not switch off %s", key)
		}
	}
}

func setsOverride(env []string, key, value string) bool {
	for _, entry := range env {
		name, got, _ := strings.Cut(entry, "=")
		index, isKey := strings.CutPrefix(name, "GIT_CONFIG_KEY_")
		if isKey && got == key && slices.Contains(env, "GIT_CONFIG_VALUE_"+index+"="+value) {
			return true
		}
	}
	return false
}
