package turnsummary_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
)

var (
	turnStart = time.Unix(1000, 0)
	turnEnd   = turnStart.Add(1500 * time.Millisecond)
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(t.Context(), "git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAWorktreeOutsideGitKeepsOnlyTheDuration(t *testing.T) {
	summary := turnsummary.Read(t.Context(), t.TempDir(), turnStart, turnEnd)
	if summary.DurationMs == nil || *summary.DurationMs != 1500 {
		t.Fatalf("duration = %v, want 1500", summary.DurationMs)
	}
	if summary.Files != nil || summary.ReadyToPush {
		t.Fatalf("summary outside git = %+v, want files unset and not ready", summary)
	}
}

func TestAnEmptyDirectoryKeepsOnlyTheDuration(t *testing.T) {
	summary := turnsummary.Read(t.Context(), "", turnStart, turnEnd)
	if summary.DurationMs == nil || summary.Files != nil {
		t.Fatalf("summary without a directory = %+v", summary)
	}
}

func TestChangedAndUntrackedFilesAreCountedAndNotReady(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "tracked.txt"))
	git(t, dir, "add", "tracked.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "new.txt"))

	summary := turnsummary.Read(t.Context(), dir, turnStart, turnEnd)
	if summary.Files == nil || *summary.Files != 2 {
		t.Fatalf("files = %v, want 2", summary.Files)
	}
	if summary.ReadyToPush {
		t.Fatal("a worktree with uncommitted files is not ready to push")
	}
}

func TestACleanBranchAheadOfItsUpstreamIsReadyToPush(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	git(t, root, "init", "-q", "--bare", remote)
	work := filepath.Join(root, "work")
	git(t, root, "clone", "-q", remote, work)
	writeFile(t, filepath.Join(work, "a.txt"))
	git(t, work, "add", "a.txt")
	git(t, work, "commit", "-q", "-m", "base")
	git(t, work, "push", "-q", "-u", "origin", "HEAD")
	writeFile(t, filepath.Join(work, "b.txt"))
	git(t, work, "add", "b.txt")
	git(t, work, "commit", "-q", "-m", "next")

	summary := turnsummary.Read(t.Context(), work, turnStart, turnEnd)
	if summary.Files == nil || *summary.Files != 0 {
		t.Fatalf("files = %v, want 0", summary.Files)
	}
	if !summary.ReadyToPush {
		t.Fatal("a clean branch one commit ahead of its upstream is ready to push")
	}
}
