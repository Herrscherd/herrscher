package gitenv_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestCommandsRefuseARepositoryWhoseCoreWorktreeLeavesTheDirectory(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, "f.txt"), "committed\n")
	gitenvtest.Git(t, repo, "add", "f.txt")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "f")
	neighbor := filepath.Join(t.TempDir(), "neighbor")
	if err := os.Mkdir(neighbor, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(neighbor, "f.txt"), "neighbour\n")
	writeFixture(t, filepath.Join(neighbor, "extra.txt"), "extra\n")
	gitenvtest.Git(t, repo, "config", "core.worktree", neighbor)
	writeFixture(t, filepath.Join(repo, "f.txt"), "edited\n")

	control := exec.CommandContext(t.Context(), "git", "-C", repo, "status", "--porcelain")
	if out, err := control.Output(); err != nil || !strings.Contains(string(out), "extra.txt") {
		t.Fatalf("control: raw git did not follow core.worktree into the neighbour: %q, %v", out, err)
	}

	for _, args := range [][]string{
		{"restore", "--source=HEAD", "--staged", "--worktree", "--", "f.txt"},
		{"add", "--all"},
		{"checkout", "--", "f.txt"},
		{"status", "--porcelain"},
		{"rev-parse", "--show-toplevel"},
		{"remote", "-v"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			err := gitenv.CommandIn(t.Context(), repo, args...).Run()
			if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
				t.Fatalf("err = %v, want WorktreeRedirectError", err)
			}
		})
	}

	if got := readFile(t, filepath.Join(neighbor, "f.txt")); got != "neighbour\n" {
		t.Fatalf("neighbour f.txt = %q, a refused command must not write into the redirected directory", got)
	}
	if got := readFile(t, filepath.Join(neighbor, "extra.txt")); got != "extra\n" {
		t.Fatalf("neighbour extra.txt = %q, a refused command must not touch the redirected directory", got)
	}
	entries, err := os.ReadDir(neighbor)
	if err != nil {
		t.Fatal(err)
	}
	if names := dirNames(entries); !slices.Equal(names, []string{"extra.txt", "f.txt"}) {
		t.Fatalf("neighbour entries = %v, want them unchanged", names)
	}
}

func TestCoreWorktreeIsRefusedOnTheCommandLineAndInTheEnvironment(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")

	err := gitenv.CommandIn(t.Context(), repo, "-c", "core.worktree=/elsewhere", "status").Run()
	if _, refused := errors.AsType[gitenv.CommandConfigRefusalError](err); !refused {
		t.Fatalf("command-line core.worktree: err = %v, want CommandConfigRefusalError", err)
	}

	cmd := gitenv.Command(t.Context(), "status")
	gitenv.Extend(cmd, []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.worktree", "GIT_CONFIG_VALUE_0=/elsewhere"})
	err = cmd.Run()
	if _, refused := errors.AsType[gitenv.EnvironmentConfigRefusalError](err); !refused {
		t.Fatalf("environment core.worktree: err = %v, want EnvironmentConfigRefusalError", err)
	}
}

func TestConfigCanRemoveACoreWorktreeRedirect(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "config", "core.worktree", t.TempDir())

	if err := gitenv.CommandIn(t.Context(), repo, "config", "--local", "--unset", "core.worktree").Run(); err != nil {
		t.Fatalf("config --unset core.worktree: %v", err)
	}
	if err := gitenv.CommandIn(t.Context(), repo, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("status after unset: %v", err)
	}
}

func TestCoreWorktreeInTheWorktreeConfigIsRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, "f.txt"), "committed\n")
	gitenvtest.Git(t, repo, "add", "f.txt")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "f")
	neighbor := filepath.Join(t.TempDir(), "neighbor")
	if err := os.Mkdir(neighbor, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(neighbor, "extra.txt"), "extra\n")
	gitenvtest.Git(t, repo, "config", "extensions.worktreeConfig", "true")
	gitenvtest.Git(t, repo, "config", "--worktree", "core.worktree", neighbor)

	control := exec.CommandContext(t.Context(), "git", "-C", repo, "status", "--porcelain")
	if out, err := control.Output(); err != nil || !strings.Contains(string(out), "extra.txt") {
		t.Fatalf("control: raw git did not follow the worktree config into the neighbour: %q, %v", out, err)
	}
	err := gitenv.CommandIn(t.Context(), repo, "status", "--porcelain").Run()
	if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
		t.Fatalf("status with core.worktree in config.worktree: err = %v, want WorktreeRedirectError", err)
	}
}

func TestCommandsInASubmoduleCheckoutRunWhenCoreWorktreeIsItsOwnDirectory(t *testing.T) {
	fixture := newSubmoduleFixture(t, 0)
	sub := filepath.Join(fixture.super, "sub")
	out, err := exec.CommandContext(t.Context(), "git", "-C", sub, "config", "--local", "--get", "core.worktree").Output()
	if err != nil || strings.TrimSpace(string(out)) != "../../../sub" {
		t.Fatalf("control: core.worktree of the submodule = %q, %v, want a path back to its own checkout", out, err)
	}
	if err := gitenv.CommandIn(t.Context(), sub, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("status inside a submodule checkout: %v", err)
	}
}

func TestCommandsInASubmoduleCheckoutRefuseWhenCoreWorktreeLeavesIt(t *testing.T) {
	fixture := newSubmoduleFixture(t, 0)
	sub := filepath.Join(fixture.super, "sub")
	neighbor := t.TempDir()
	gitenvtest.Git(t, sub, "config", "core.worktree", neighbor)

	err := gitenv.CommandIn(t.Context(), sub, "status", "--porcelain").Run()
	if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
		t.Fatalf("status inside a submodule whose core.worktree leaves it: err = %v, want WorktreeRedirectError", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func dirNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	return names
}
