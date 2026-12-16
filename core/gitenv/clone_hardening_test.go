package gitenv_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestCloneRefusesTheRecurseSubmodulesOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	for _, option := range []string{"--recurse-submodules", "--recurse-submodules=on-demand", "--recursive"} {
		t.Run(option, func(t *testing.T) {
			requireRefusal(t, gitenv.Command(t.Context(), "clone", option, origin, filepath.Join(t.TempDir(), "clone")), option)
		})
	}
}

func TestCloneRefusesAConfigOptionThatSetsAHookPath(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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
		{"abbreviated long option", func(dst string) []string {
			return []string{"clone", "--confi", "core.hooksPath=" + hooks, origin, dst}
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
	t.Run("key in another case", func(t *testing.T) {
		requireRefusal(t, gitenv.Command(t.Context(), "clone", "-c", "Core.HooksPath="+hooks, origin, filepath.Join(t.TempDir(), "clone")), "Core.HooksPath")
	})
	if fired(marker) {
		t.Fatal("a refused clone still ran the hook its option set")
	}
}

func TestCloneRefusesAConfigKeyThatSteersTheTransport(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	cases := []struct {
		name, key, value string
	}{
		{"askpass command", "core.askPass", "x"},
		{"credential helper", "credential.helper", "x"},
		{"git proxy", "core.gitProxy", "x"},
		{"fsmonitor", "core.fsmonitor", "x"},
		{"filter driver", "filter.x.clean", "x"},
		{"diff driver", "diff.x.command", "x"},
		{"protocol gate", "protocol.file.allow", "always"},
		{"included file", "include.path", "x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv := []string{"clone", "-c", tc.key + "=" + tc.value, origin, filepath.Join(t.TempDir(), "clone")}
			requireRefusal(t, gitenv.Command(t.Context(), argv...), tc.key)
		})
	}
}

func TestCloneRefusesATemplateDirThatWouldRunAHook(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	marker := filepath.Join(t.TempDir(), "fired")
	template := t.TempDir()
	if err := os.MkdirAll(filepath.Join(template, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(template, "hooks", "post-checkout"), "#!/bin/sh\necho fired >> '"+marker+"'\nexit 0\n")
	for _, key := range []string{"init.templateDir", "INIT.TEMPLATEDIR"} {
		t.Run(key, func(t *testing.T) {
			argv := []string{"clone", "-c", key + "=" + template, origin, filepath.Join(t.TempDir(), "clone")}
			requireRefusal(t, gitenv.Command(t.Context(), argv...), key)
		})
	}
	if fired(marker) {
		t.Fatal("a refused clone still ran the post-checkout hook of its template")
	}
}

func TestCloneKeepsAConfigOptionThatSetsNoTransportKey(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := gitenv.Command(t.Context(), "clone", "-q", "-c", "user.name=fixture", origin, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone with a non-transport -c: %v\n%s", err, out)
	}
	if got := gitenvtest.Git(t, clone, "config", "--local", "user.name"); got != "fixture" {
		t.Fatalf("user.name of the clone is %q, want the -c value", got)
	}
}
