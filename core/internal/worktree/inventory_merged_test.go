package worktree

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func newWorkshopToPrune(t *testing.T) *workshop {
	t.Helper()
	shop := newWorkshop(t)
	gitenvtest.Git(t, shop.repo, "branch", "merged")
	shop.addUnmergedBranch(t, "unmerged")
	shop.addFreeWorktree(t, "alpha")
	return shop
}

func (w *workshop) review(t *testing.T) MergedReview {
	t.Helper()
	review, err := w.inventory().ReviewMerged(t.Context(), Target{Project: "work"})
	if err != nil {
		t.Fatal(err)
	}
	return review
}

func (w *workshop) checkOutMergedBranch(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gap")
	gitenvtest.Git(t, w.repo, "worktree", "add", "-q", path, "merged")
	return path
}

func TestReviewMergedListsOnlyWhatCanGoAndDeletesNothing(t *testing.T) {
	shop := newWorkshopToPrune(t)

	review := shop.review(t)
	want := []MergedBranch{{Name: "merged", Commit: gitenvtest.Git(t, shop.repo, "rev-parse", "merged")}}
	if review.Base != "main" || review.Fingerprint == "" || review.Truncated || !slices.Equal(review.Branches, want) {
		t.Fatalf("review = %+v, want only %+v", review, want)
	}
	if !hasBranch(t, shop.repo, "merged") {
		t.Fatal("the review deleted a branch")
	}
}

func TestReviewMergedRefusesAStaleDefaultBranch(t *testing.T) {
	shop := newWorkshop(t)
	loseDefaultBranch(t, shop.repo)

	_, err := shop.inventory().ReviewMerged(t.Context(), Target{Project: "work"})
	requireRefusal(t, err, RefusedStaleBase, "work")
}

func TestPruneMergedDeletesOnlyTheReviewedBranches(t *testing.T) {
	shop := newWorkshopToPrune(t)

	pruning, err := shop.inventory().PruneMerged(t.Context(), Target{Project: "work"}, shop.review(t).Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pruning.Deleted, []string{"merged"}) || len(pruning.Kept) != 0 {
		t.Fatalf("pruning = %+v, want merged deleted and nothing kept", pruning)
	}
	if hasBranch(t, shop.repo, "merged") {
		t.Fatal("the merged branch is still there")
	}
	for _, name := range []string{"main", "unmerged", sessionBranchOf("alpha")} {
		if !hasBranch(t, shop.repo, name) {
			t.Fatalf("%s was deleted", name)
		}
	}
}

func TestPruneMergedRefusesAReviewThatChanged(t *testing.T) {
	shop := newWorkshopToPrune(t)
	read := shop.review(t).Fingerprint
	gitenvtest.Git(t, shop.repo, "branch", "late")

	_, err := shop.inventory().PruneMerged(t.Context(), Target{Project: "work"}, read)
	requireRefusal(t, err, RefusedUnconfirmedPlan, shop.review(t).Fingerprint)
	if !hasBranch(t, shop.repo, "merged") {
		t.Fatal("a refused prune deleted a branch")
	}
}

func TestPruneMergedRefusesAReviewThatIsNotWhole(t *testing.T) {
	shop := newWorkshopToPrune(t)
	generateBranches(t, shop.repo)
	review := shop.review(t)
	if !review.Truncated {
		t.Fatal("the review is not marked truncated")
	}

	_, err := shop.inventory().PruneMerged(t.Context(), Target{Project: "work"}, review.Fingerprint)
	requireRefusal(t, err, RefusedPartialReview, "work")
	if !hasBranch(t, shop.repo, "merged") {
		t.Fatal("a refused prune deleted a branch")
	}
}

func TestPruneKeepsABranchThatMovedAfterTheReview(t *testing.T) {
	shop := newWorkshopToPrune(t)
	reviewed := shop.review(t).Branches[0]
	gitenvtest.Git(t, shop.repo, "branch", "-f", "merged", "unmerged")

	deleted, reason, err := shop.inventory().prune(t.Context(), shop.repo, reviewed)
	if err != nil || deleted || reason != KeptMoved {
		t.Fatalf("prune = %v, %v, %v, want the branch kept as moved", deleted, reason, err)
	}
}

func TestPruneKeepsABranchCheckedOutAfterTheReview(t *testing.T) {
	shop := newWorkshopToPrune(t)
	reviewed := shop.review(t).Branches[0]
	path := shop.checkOutMergedBranch(t)

	deleted, reason, err := shop.inventory().prune(t.Context(), shop.repo, reviewed)
	if err != nil || deleted || reason != KeptCheckedOut {
		t.Fatalf("prune = %v, %v, %v, want the branch kept as checked out", deleted, reason, err)
	}
	if !hasBranch(t, shop.repo, "merged") {
		t.Fatal("the worktree lost its branch")
	}
	if head := gitenvtest.Git(t, path, "rev-parse", "--abbrev-ref", "HEAD"); head != "merged" {
		t.Fatalf("the worktree is on %q, want merged", head)
	}
}

func TestSettleKeepsTheCommitOfABranchRecreatedDuringThePrune(t *testing.T) {
	shop := newWorkshopToPrune(t)
	reviewed := shop.review(t).Branches[0]
	path := shop.checkOutMergedBranch(t)
	commitEmpty(t, path, "made in the gap")
	made := gitenvtest.Git(t, path, "rev-parse", "HEAD")

	deleted, reason, err := shop.inventory().settle(t.Context(), shop.repo, reviewed)
	if err != nil || deleted || reason != KeptCheckedOut {
		t.Fatalf("settle = %v, %v, %v, want the branch kept as checked out", deleted, reason, err)
	}
	if got := gitenvtest.Git(t, shop.repo, "rev-parse", "refs/heads/merged"); got != made || got == reviewed.Commit {
		t.Fatalf("merged is at %s, want the commit made in the gap %s", got, made)
	}
}

func TestSettleKeepsABranchItCannotPutBack(t *testing.T) {
	shop := newWorkshopToPrune(t)
	reviewed := shop.review(t).Branches[0]
	shop.checkOutMergedBranch(t)
	gitenvtest.Git(t, shop.repo, "update-ref", "-d", "refs/heads/merged")
	if err := os.WriteFile(filepath.Join(shop.repo, ".git", "refs", "heads", "merged.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	shop.log = slog.New(slog.NewTextHandler(&logged, nil))

	deleted, reason, err := shop.inventory().settle(t.Context(), shop.repo, reviewed)
	if err != nil || deleted || reason != KeptNotRestored {
		t.Fatalf("settle = %v, %v, %v, want the branch kept as not restored", deleted, reason, err)
	}
	if !strings.Contains(logged.String(), "refs/heads/merged") || !strings.Contains(logged.String(), "branch not restored") {
		t.Fatalf("the warning names neither the ref nor the cause: %q", logged.String())
	}
}
