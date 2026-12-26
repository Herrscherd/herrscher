package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestDropBranchFreesTheNameAfterAFailedCreation(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)

	checkout, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/retry", "")
	if err != nil {
		t.Fatalf("checkout branch: %v", err)
	}
	if err = w.RemoveAt(t.Context(), repo, checkout.Path, true); err != nil {
		t.Fatalf("remove worktree: %v", err)
	}
	dropped, err := w.DropBranch(t.Context(), repo, checkout.Created)
	if err != nil || !dropped {
		t.Fatalf("drop branch = %v, %v; want true, nil", dropped, err)
	}

	retry, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/retry", "")
	if err != nil {
		t.Fatalf("second try with the same name: %v", err)
	}
	if got := checkoutGit(t, retry.Path, "branch", "--show-current"); got != "feature/retry" {
		t.Fatalf("worktree on branch %q, want feature/retry", got)
	}
}

func TestDropBranchKeepsABranchThatGotAnExtraCommit(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)

	checkout, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/work", "")
	if err != nil {
		t.Fatalf("checkout branch: %v", err)
	}
	commitFile(t, checkout.Path, "work.txt", "work\n", "work done")
	if err = w.RemoveAt(t.Context(), repo, checkout.Path, true); err != nil {
		t.Fatalf("remove worktree: %v", err)
	}

	dropped, err := w.DropBranch(t.Context(), repo, checkout.Created)
	if err != nil || dropped {
		t.Fatalf("drop branch = %v, %v; want false, nil", dropped, err)
	}
	if !branchExistsOrFail(t, w, repo, "feature/work") {
		t.Fatal("branch with an extra commit was deleted")
	}
}

func TestRefusedCheckoutNeverHandsOutABranchToDrop(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "branch", "feat")

	checkout, err := w.CheckoutBranch(t.Context(), repo, "x", "feat", "")
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Refusal != RefusedBranchExists {
		t.Fatalf("err = %v, want RefusedBranchExists", err)
	}
	if checkout.Created != (BranchCreation{}) {
		t.Fatalf("refused checkout reports created branch %+v", checkout.Created)
	}
	if !branchExistsOrFail(t, w, repo, "feat") {
		t.Fatal("pre-existing branch removed by a refused checkout")
	}
}

func TestCheckoutBranchLeavesNoBranchWhenTheWorktreeCannotBeAdded(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	target := w.Path(repo, "x")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "occupied"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/orphan", ""); err == nil {
		t.Fatal("checkout into an occupied folder accepted")
	}
	if branchExistsOrFail(t, w, repo, "feature/orphan") {
		t.Fatal("branch left behind after the worktree could not be added")
	}
}

func branchExistsOrFail(t *testing.T, w *Worktreer, repo, branch string) bool {
	t.Helper()
	exists, err := w.BranchExistsAt(t.Context(), repo, branch)
	if err != nil {
		t.Fatalf("branch exists at %s: %v", branch, err)
	}
	return exists
}

func TestCheckoutBranchRefusesABranchCreatedByAnotherPartyBeforeItsCreation(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	w.beforeBranch = func(dir, branch string) {
		checkoutGit(t, dir, "branch", branch)
	}

	checkout, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/raced", "")
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Refusal != RefusedBranchExists {
		t.Fatalf("err = %v, want RefusedBranchExists", err)
	}
	if checkout.Created != (BranchCreation{}) {
		t.Fatalf("raced checkout reports created branch %+v", checkout.Created)
	}
	if !branchExistsOrFail(t, w, repo, "feature/raced") {
		t.Fatal("branch created by another party was dropped")
	}
	if _, statErr := os.Stat(w.Path(repo, "x")); !os.IsNotExist(statErr) {
		t.Fatalf("worktree added on a raced branch: %v", statErr)
	}
}

func TestDropBranchRefusesAnInvalidNameBeforeGit(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	start := checkoutGit(t, repo, "rev-parse", "HEAD")

	dropped, err := w.DropBranch(t.Context(), repo, BranchCreation{Branch: "..x", Start: start})
	if err == nil || dropped {
		t.Fatalf("drop branch ..x = %v, %v; want false and an error", dropped, err)
	}
	if !strings.Contains(err.Error(), "..x") {
		t.Fatalf("error %q does not name the refused branch", err)
	}
}

func TestCheckoutBranchNamesAnUnknownBaseAndCreatesNothing(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)

	_, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/nobase", "nope/missing")
	if err == nil || !strings.Contains(err.Error(), "nope/missing") {
		t.Fatalf("err = %v, want the unknown base named", err)
	}
	if branchExistsOrFail(t, w, repo, "feature/nobase") {
		t.Fatal("branch created on an unknown base")
	}
	if _, statErr := os.Stat(w.Path(repo, "x")); !os.IsNotExist(statErr) {
		t.Fatalf("worktree added on an unknown base: %v", statErr)
	}
}
