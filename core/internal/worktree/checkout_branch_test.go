package worktree

import (
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestCheckoutBranchCreatesTheNamedBranchInTheSessionWorktree(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "branch", "feat")

	checkout, err := w.CheckoutBranch(t.Context(), repo, "x", "feature/x", "feat")
	if err != nil {
		t.Fatalf("checkout branch: %v", err)
	}
	if checkout.Base != "feat" || checkout.Path != w.Path(repo, "x") {
		t.Fatalf("checkout = %+v, want base feat on the session worktree", checkout)
	}
	if got := checkoutGit(t, checkout.Path, "branch", "--show-current"); got != "feature/x" {
		t.Fatalf("worktree on branch %q, want feature/x", got)
	}
}

func TestCheckoutBranchRefusesABranchThatExists(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "branch", "feat")

	_, err := w.CheckoutBranch(t.Context(), repo, "x", "feat", "")
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Refusal != RefusedBranchExists {
		t.Fatalf("err = %v, want RefusedBranchExists", err)
	}
	if _, statErr := os.Stat(w.Path(repo, "x")); statErr == nil {
		t.Fatal("worktree created for a refused branch")
	}
}

func TestCheckoutBranchRefusesAnOptionLikeName(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)

	if _, err := w.CheckoutBranch(t.Context(), repo, "x", "-f", ""); err == nil {
		t.Fatal("option-like branch name accepted")
	}
	if _, statErr := os.Stat(w.Path(repo, "x")); statErr == nil {
		t.Fatal("worktree created for an option-like branch name")
	}
}

func TestCheckoutBranchOutsideGitRepoFails(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")

	if _, err := w.CheckoutBranch(t.Context(), t.TempDir(), "x", "feature/x", "feat"); err == nil {
		t.Fatal("branch checkout outside a git repo accepted")
	}
}
