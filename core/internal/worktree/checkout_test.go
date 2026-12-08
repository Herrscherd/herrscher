package worktree

import (
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func checkoutGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckoutRecordsHeadBranchWhenNoBaseGiven(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "checkout", "-b", "develop")

	checkout, err := w.Checkout(t.Context(), repo, "x", "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if checkout.Base != "develop" {
		t.Fatalf("base = %q, want the branch HEAD was on", checkout.Base)
	}
}

func TestCheckoutRecordsHeadCommitWhenDetached(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "checkout", "--detach")
	head := checkoutGit(t, repo, "rev-parse", "HEAD")

	checkout, err := w.Checkout(t.Context(), repo, "x", "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if checkout.Base != head {
		t.Fatalf("base = %q, want the detached commit %q", checkout.Base, head)
	}
}

func TestCheckoutReportsRequestedBaseWhenApplied(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	checkoutGit(t, repo, "branch", "feat")

	checkout, err := w.Checkout(t.Context(), repo, "x", "feat")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if checkout.Base != "feat" || checkout.Path != w.Path(repo, "x") {
		t.Fatalf("checkout = %+v, want base feat on the session worktree", checkout)
	}
}

func TestCheckoutReportsNoBaseWhenWorktreeReused(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	if _, err := w.Checkout(t.Context(), repo, "x", ""); err != nil {
		t.Fatalf("first checkout: %v", err)
	}

	checkout, err := w.Checkout(t.Context(), repo, "x", "feat")
	if err != nil {
		t.Fatalf("second checkout: %v", err)
	}
	if checkout.Base != "" || checkout.Path != w.Path(repo, "x") {
		t.Fatalf("reused worktree reported base %q, want none", checkout.Base)
	}
}

func TestCheckoutReportsNoBaseWhenBranchPreexists(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")
	repo := initRepo(t)
	first, err := w.Checkout(t.Context(), repo, "x", "")
	if err != nil {
		t.Fatalf("first checkout: %v", err)
	}
	checkoutGit(t, repo, "worktree", "remove", "--force", first.Path)

	checkout, err := w.Checkout(t.Context(), repo, "x", "feat")
	if err != nil {
		t.Fatalf("checkout over a preexisting branch: %v", err)
	}
	if checkout.Base != "" {
		t.Fatalf("base = %q, want none because the branch preexisted", checkout.Base)
	}
	if _, err := os.Stat(checkout.Path); err != nil {
		t.Fatalf("worktree not on disk: %v", err)
	}
}

func TestCheckoutOutsideGitRepoRecordsNothing(t *testing.T) {
	w := NewWorktreer(clitext.NewMessages(), "inst")

	checkout, err := w.Checkout(t.Context(), t.TempDir(), "x", "feat")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if checkout != (Checkout{}) {
		t.Fatalf("checkout = %+v, want zero value outside a git repo", checkout)
	}
}
