package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestExecRunnerRunsGitInTheRunDirRepoNotTheProcessDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := gitenvtest.NewRepo(t, "main")
	writeRunDirFixture(t, filepath.Join(repo, ".gitattributes"), "*.txt filter=trap\n")
	writeRunDirFixture(t, filepath.Join(repo, "f.txt"), "one\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	writeRunDirFixture(t, filepath.Join(repo, "f.txt"), "uno\n")
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "trap.sh")
	writeRunDirFixture(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\ncat\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "config", "filter.trap.clean", script)
	out, err := execRunner(t.Context(), repo, nil, toolGit, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, " M f.txt") {
		t.Fatalf("status = %q, want the dirty f.txt of the run dir repository (git ran outside it)", out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git status through execRunner ran the clean filter the repo sets")
	}
}

func writeRunDirFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
