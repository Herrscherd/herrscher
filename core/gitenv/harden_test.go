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
			repo := trackedRepoWithDirtyFile(t)
			marker := filepath.Join(t.TempDir(), "fired")
			gitenvtest.Git(t, repo, "config", tc.key, trapScript(t, marker))
			for _, args := range tc.commands {
				if out, err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
				}
				if _, err := os.Stat(marker); err == nil {
					t.Fatalf("git %s ran the command the repo sets at %s", strings.Join(args, " "), tc.key)
				}
			}
		})
	}
}

func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func trackedRepoWithDirtyFile(t *testing.T) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, ".gitattributes"), "*.txt diff=trap\n")
	writeFixture(t, filepath.Join(repo, "f.txt"), "one\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	writeFixture(t, filepath.Join(repo, "f.txt"), "two\n")
	gitenvtest.Git(t, repo, "commit", "-q", "-am", "two")
	writeFixture(t, filepath.Join(repo, "f.txt"), "three\n")
	return repo
}

func trapScript(t *testing.T, marker string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "trap.sh")
	writeFixture(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\n")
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
