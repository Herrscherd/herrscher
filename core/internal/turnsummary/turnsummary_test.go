package turnsummary_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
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

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	for _, name := range files {
		write(t, filepath.Join(dir, name), "base\n")
	}
	if len(files) > 0 {
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "base")
	}
	return dir
}

func finish(t *testing.T, mark turnsummary.Mark) (files *int, ready bool) {
	t.Helper()
	summary := mark.Finish(t.Context(), time.Now())
	if summary.DurationMs == nil {
		t.Fatal("the summary has no duration")
	}
	return summary.Files, summary.ReadyToPush
}

func expectFiles(t *testing.T, files *int, want int) {
	t.Helper()
	if files == nil || *files != want {
		t.Fatalf("files = %v, want %d", files, want)
	}
}

func TestAWorktreeOutsideGitKeepsOnlyTheDuration(t *testing.T) {
	dir := t.TempDir()
	files, ready := finish(t, turnsummary.Begin(t.Context(), dir))
	if files != nil || ready {
		t.Fatalf("outside git: files = %v, ready = %v; want unset and not ready", files, ready)
	}
}

func TestAnEmptyDirectoryKeepsOnlyTheDuration(t *testing.T) {
	files, ready := finish(t, turnsummary.Begin(t.Context(), ""))
	if files != nil || ready {
		t.Fatalf("no directory: files = %v, ready = %v", files, ready)
	}
}

func TestATurnThatCommitsTwoFilesCountsTwo(t *testing.T) {
	dir := repo(t, "keep.txt")
	mark := turnsummary.Begin(t.Context(), dir)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "turn")
	files, _ := finish(t, mark)
	expectFiles(t, files, 2)
}

func TestAFileDirtyBeforeAndUntouchedIsNotCounted(t *testing.T) {
	dir := repo(t, "tracked.txt")
	write(t, filepath.Join(dir, "tracked.txt"), "dirty before\n")
	mark := turnsummary.Begin(t.Context(), dir)
	files, _ := finish(t, mark)
	expectFiles(t, files, 0)
}

func TestAFileDirtyBeforeAndRetouchedIsCounted(t *testing.T) {
	dir := repo(t, "tracked.txt")
	write(t, filepath.Join(dir, "tracked.txt"), "dirty before\n")
	mark := turnsummary.Begin(t.Context(), dir)
	write(t, filepath.Join(dir, "tracked.txt"), "retouched during the turn\n")
	files, _ := finish(t, mark)
	expectFiles(t, files, 1)
}

func TestACommitAndLeftoverOfTheSameFileCountsOne(t *testing.T) {
	dir := repo(t, "f.txt")
	mark := turnsummary.Begin(t.Context(), dir)
	write(t, filepath.Join(dir, "f.txt"), "committed\n")
	git(t, dir, "commit", "-q", "-am", "turn")
	write(t, filepath.Join(dir, "f.txt"), "left uncommitted\n")
	files, _ := finish(t, mark)
	expectFiles(t, files, 1)
}

func TestAnUntrackedFileCreatedByTheTurnIsCounted(t *testing.T) {
	dir := repo(t, "keep.txt")
	mark := turnsummary.Begin(t.Context(), dir)
	write(t, filepath.Join(dir, "new.txt"), "new\n")
	files, _ := finish(t, mark)
	expectFiles(t, files, 1)
}

func TestABranchNeverPushedWithACommitIsReadyToPush(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	git(t, root, "init", "-q", "--bare", remote)
	work := filepath.Join(root, "work")
	git(t, root, "clone", "-q", remote, work)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	git(t, work, "add", "a.txt")
	git(t, work, "commit", "-q", "-m", "base")
	git(t, work, "push", "-q", "origin", "HEAD")
	git(t, work, "checkout", "-q", "-b", "feat")
	mark := turnsummary.Begin(t.Context(), work)
	write(t, filepath.Join(work, "b.txt"), "b\n")
	git(t, work, "add", "b.txt")
	git(t, work, "commit", "-q", "-m", "next")
	files, ready := finish(t, mark)
	expectFiles(t, files, 1)
	if !ready {
		t.Fatal("a clean branch never pushed with a commit is ready to push")
	}
}

func TestARepositoryWithoutARemoteIsNotReadyToPush(t *testing.T) {
	dir := repo(t, "a.txt")
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "next")
	_, ready := finish(t, turnsummary.Begin(t.Context(), dir))
	if ready {
		t.Fatal("a repository without a remote is not ready to push")
	}
}
