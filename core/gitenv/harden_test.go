package gitenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestRepoConfigCannotMakeGitReadsRunACommand(t *testing.T) {
	cases := []struct {
		key      string
		commands [][]string
	}{
		{"core.fsmonitor", [][]string{{"status", "--porcelain"}, {"ls-files"}, {"diff", "--name-only"}}},
		{"diff.external", [][]string{{"diff"}, {"show", "HEAD"}, {"log", "-p", "-1"}}},
		{"diff.trap.textconv", [][]string{{"diff"}, {"show", "HEAD"}, {"log", "-p", "-1"}}},
		{"diff.trap.command", [][]string{{"diff"}, {"show", "HEAD"}, {"log", "-p", "-1"}}},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			isolateGitConfig(t)
			repo := trackedRepoWithDirtyFile(t, "*.txt diff=trap\n")
			marker := filepath.Join(t.TempDir(), "fired")
			gitenvtest.Git(t, repo, "config", tc.key, trapScript(t, marker))
			for _, args := range tc.commands {
				runHardened(t, repo, marker, args)
			}
		})
	}
}

func TestRepoFilterCannotMakeGitRunACommand(t *testing.T) {
	cases := []struct {
		name     string
		setup    func(t *testing.T, repo, script string)
		commands [][]string
	}{
		{"clean", localConfig("filter.trap.clean"), [][]string{{"status", "--porcelain"}, {"diff"}, {"diff", "--numstat"}, {"add", "f.txt"}, {"stash"}}},
		{"smudge", localConfig("filter.trap.smudge"), [][]string{{"checkout", "--force", "--detach", "HEAD~1"}, {"reset", "--hard", "-q"}, {"worktree", "add", "-q", "--detach", "linked", "HEAD"}}},
		{"process", localConfig("filter.trap.process"), [][]string{{"status", "--porcelain"}, {"diff"}}},
		{"required", requiredLocalFilter, [][]string{{"status", "--porcelain"}, {"diff"}}},
		{"worktree config", worktreeConfigFilter, [][]string{{"status", "--porcelain"}, {"diff"}}},
		{"included file", includedFilter, [][]string{{"status", "--porcelain"}, {"diff"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateGitConfig(t)
			repo := trackedRepoWithDirtyFile(t, "*.txt filter=trap\n")
			marker := filepath.Join(t.TempDir(), "fired")
			tc.setup(t, repo, trapScript(t, marker))
			for _, args := range tc.commands {
				runHardened(t, repo, marker, args)
			}
		})
	}
}

func TestGlobalFilterStillRuns(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=trap\n")
	marker := filepath.Join(t.TempDir(), "fired")
	globalConfig := filepath.Join(t.TempDir(), "global.cfg")
	writeFixture(t, globalConfig, "[filter \"trap\"]\n\tclean = "+trapScript(t, marker)+"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	if out, err := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain").CombinedOutput(); err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("a filter defined in the global configuration did not run: it is outside the repository's control and must stay active")
	}
}

func runHardened(t *testing.T, repo, marker string, args []string) {
	t.Helper()
	if out, err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("git %s ran the command the repo sets (marker %s)", strings.Join(args, " "), marker)
	}
}

func localConfig(key string) func(t *testing.T, repo, script string) {
	return func(t *testing.T, repo, script string) {
		t.Helper()
		gitenvtest.Git(t, repo, "config", key, script)
	}
}

func requiredLocalFilter(t *testing.T, repo, script string) {
	t.Helper()
	gitenvtest.Git(t, repo, "config", "filter.trap.clean", script)
	gitenvtest.Git(t, repo, "config", "filter.trap.required", "true")
}

func worktreeConfigFilter(t *testing.T, repo, script string) {
	t.Helper()
	gitenvtest.Git(t, repo, "config", "extensions.worktreeConfig", "true")
	gitenvtest.Git(t, repo, "config", "--worktree", "filter.trap.clean", script)
}

func includedFilter(t *testing.T, repo, script string) {
	t.Helper()
	included := filepath.Join(repo, ".git", "herrscher-included.cfg")
	writeFixture(t, included, "[filter \"trap\"]\n\tclean = "+script+"\n")
	gitenvtest.Git(t, repo, "config", "include.path", included)
}

func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("LC_ALL", "C")
}

func trackedRepoWithDirtyFile(t *testing.T, attributes string) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, ".gitattributes"), attributes)
	writeFixture(t, filepath.Join(repo, "f.txt"), "one\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	writeFixture(t, filepath.Join(repo, "f.txt"), "two\n")
	gitenvtest.Git(t, repo, "commit", "-q", "-am", "two")
	writeFixture(t, filepath.Join(repo, "f.txt"), "tre\n")
	return repo
}

func trapScript(t *testing.T, marker string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "trap.sh")
	writeFixture(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\ncat\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
