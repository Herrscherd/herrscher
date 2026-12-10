package worktree

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

func TestMergeIntoRefusesBranchThatLooksLikeFlag(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	commitFile(t, repo, "f.txt", "base\n", "base file")

	_, _, err := w.MergeInto(t.Context(), repo, "-sevil")
	failure, ok := errors.AsType[FailureError](err)
	if !ok || failure.Key != clitext.WorktreeFlagBranch {
		t.Fatalf("err = %v, want a %s refusal", err, clitext.WorktreeFlagBranch)
	}
}

func TestSessionBranchRefusesBranchThatLooksLikeFlag(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	wt := filepath.Join(t.TempDir(), "wt")
	gitAt(t, repo, "update-ref", "refs/heads/-sevil", "HEAD")
	gitAt(t, repo, "worktree", "add", "--detach", wt, "HEAD")
	gitAt(t, wt, "symbolic-ref", "HEAD", "refs/heads/-sevil")

	branch, err := SessionBranch(t.Context(), w, wt)
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want gitref.ErrLooksLikeFlag", err)
	}
	if branch != "" {
		t.Fatalf("branch = %q, want empty on refusal", branch)
	}
}

func TestMergeStrategyBranchNeverRunsStrategyProgram(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	commitFile(t, repo, "f.txt", "base\n", "base file")
	current := currentBranch(t, repo)
	gitAt(t, repo, "checkout", "-q", "-b", "side")
	commitFile(t, repo, "side.txt", "side\n", "side work")
	gitAt(t, repo, "checkout", "-q", current)
	commitFile(t, repo, "main.txt", "main\n", "main work")
	gitAt(t, repo, "config", "branch."+current+".remote", ".")
	gitAt(t, repo, "config", "branch."+current+".merge", "refs/heads/side")
	gitAt(t, repo, "update-ref", "refs/heads/-sevil", "side")

	marker := filepath.Join(t.TempDir(), "fired")
	shims := t.TempDir()
	writeStrategyShim(t, filepath.Join(shims, "git-merge-evil"), marker)
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))

	rawMerge(t, repo, "--no-edit", "-sevil")
	if !fired(marker) {
		t.Fatal("control: raw git merge -sevil did not run git-merge-evil")
	}
	removeFired(t, marker)

	rawMerge(t, repo, "--no-edit", "--end-of-options", "-sevil")
	if fired(marker) {
		t.Fatal("control: raw git merge --end-of-options -sevil ran git-merge-evil")
	}

	_, _, err := w.MergeInto(t.Context(), repo, "-sevil")
	failure, ok := errors.AsType[FailureError](err)
	if !ok || failure.Key != clitext.WorktreeFlagBranch {
		t.Fatalf("err = %v, want a %s refusal", err, clitext.WorktreeFlagBranch)
	}
	if fired(marker) {
		t.Fatal("MergeInto ran git-merge-evil before refusing")
	}
}

func currentBranch(t *testing.T, repo string) string {
	t.Helper()
	out, err := gitenv.Command(t.Context(), "-C", repo, "symbolic-ref", "--short", "HEAD").Output()
	if err != nil {
		t.Fatalf("symbolic-ref: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func writeStrategyShim(t *testing.T, path, marker string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func rawMerge(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo, "merge"}, args...)...)
	if err := cmd.Run(); err != nil {
		t.Logf("raw git merge %v: %v", args, err)
	}
}

func fired(marker string) bool {
	_, err := os.Stat(marker)
	return err == nil
}

func removeFired(t *testing.T, marker string) {
	t.Helper()
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
}
