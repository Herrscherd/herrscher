package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestPullDoesNotRunTheSmudgeOfTheSourceRepo(t *testing.T) {
	isolateSourceGit(t)
	origin := gitenvtest.NewRepo(t, "main")
	writeSourceFile(t, filepath.Join(origin, "go.mod"), "module github.com/Herrscherd/herrscher\n\ngo 1.23\n")
	writeSourceFile(t, filepath.Join(origin, ".gitattributes"), "*.txt filter=trap\n")
	writeSourceFile(t, filepath.Join(origin, "f.txt"), "one\n")
	gitenvtest.Git(t, origin, "add", ".")
	gitenvtest.Git(t, origin, "commit", "-q", "-m", "one")

	marker := filepath.Join(t.TempDir(), "fired")
	control := cloneWithTrapSmudge(t, origin, marker)
	src := cloneWithTrapSmudge(t, origin, marker)

	writeSourceFile(t, filepath.Join(origin, "f.txt"), "two\n")
	gitenvtest.Git(t, origin, "commit", "-q", "-am", "two")

	rawPull(t, control)
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("control: raw git pull did not run the smudge the source repo sets")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}

	if err := Pull(context.Background(), clitext.NewMessages(), i18n.English, src); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("Pull ran the smudge the source repo sets")
	}
}

func isolateSourceGit(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func cloneWithTrapSmudge(t *testing.T, origin, marker string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "src")
	gitenvtest.Git(t, t.TempDir(), "clone", "-q", origin, dst)
	script := filepath.Join(t.TempDir(), "trap.sh")
	writeSourceFile(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\ncat\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, dst, "config", "filter.trap.smudge", script)
	return dst
}

func rawPull(t *testing.T, dir string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "pull", "--ff-only").CombinedOutput(); err != nil {
		t.Logf("raw git pull: %v\n%s", err, out)
	}
}

func writeSourceFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
