package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func newTestRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return gitenvtest.NewRepo(t, "main")
}

func TestLocalGitDoesNotRunTheFsmonitorOfTheRepoItReads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := gitenvtest.NewRepo(t, "main")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", "f.txt")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "trap.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho fired >> '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "config", "core.fsmonitor", script)
	if err := (Local{}).Command(t.Context(), repo, "git", "status", "--porcelain").Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git status through runner.Local ran the fsmonitor the repo sets")
	}
}

func TestLocalGitNeutralisesTheFiltersOfTheRepoItRuns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := gitenvtest.NewRepo(t, "main")
	if err := os.WriteFile(filepath.Join(repo, ".gitattributes"), []byte("*.txt filter=trap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("uno\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "trap.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho fired >> '"+marker+"'\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "config", "filter.trap.clean", script)
	if err := (Local{}).Command(t.Context(), repo, "git", "status", "--porcelain").Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git status through runner.Local ran the clean filter the repo sets")
	}
}
