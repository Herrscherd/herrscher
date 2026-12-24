package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// MergedBranch is a branch the default branch holds, at the commit it was read at.
type MergedBranch struct {
	Name   string
	Commit string
}

// MergedReview lists the branches of a repository that can go: merged in Base and checked out nowhere. Its Fingerprint
// names exactly that list, which is incomplete when Truncated.
type MergedReview struct {
	Base        string
	Fingerprint string
	Truncated   bool
	Branches    []MergedBranch
}

// KeptReason says why a branch of a review was not deleted.
type KeptReason int

// Reasons to keep a branch.
const (
	// KeptMoved is a branch that got a new commit after the review.
	KeptMoved KeptReason = iota
	// KeptCheckedOut is a branch a worktree checked out after the review.
	KeptCheckedOut
	// KeptNotRestored is a branch a worktree checked out while it was being deleted, and that could not be put back.
	KeptNotRestored
)

// KeptBranch is a branch of a review that was not deleted.
type KeptBranch struct {
	Name   string
	Reason KeptReason
}

// Pruning is a review and what became of its branches.
type Pruning struct {
	Review  MergedReview
	Deleted []string
	Kept    []KeptBranch
}

// ReviewMerged returns the merged branches of the repository target names, and deletes nothing.
func (i *Inventory) ReviewMerged(ctx context.Context, target Target) (MergedReview, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return MergedReview{}, err
	}
	return reviewMerged(ctx, dir, target.Project)
}

// PruneMerged deletes the merged branches of the repository target names, only when they are still the ones of the
// review fingerprint names.
func (i *Inventory) PruneMerged(ctx context.Context, target Target, fingerprint string) (Pruning, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return Pruning{}, err
	}
	review, err := reviewMerged(ctx, dir, target.Project)
	if err != nil {
		return Pruning{}, err
	}
	if review.Truncated {
		return Pruning{}, refuse(RefusedPartialReview, target.Project)
	}
	if fingerprint != review.Fingerprint {
		return Pruning{}, refuse(RefusedUnconfirmedPlan, review.Fingerprint)
	}
	pruning := Pruning{Review: review}
	for _, branch := range review.Branches {
		deleted, reason, pruneErr := i.prune(ctx, dir, branch)
		if pruneErr != nil {
			return Pruning{}, pruneErr
		}
		if deleted {
			pruning.Deleted = append(pruning.Deleted, branch.Name)
			continue
		}
		pruning.Kept = append(pruning.Kept, KeptBranch{Name: branch.Name, Reason: reason})
	}
	return pruning, nil
}

func reviewMerged(ctx context.Context, dir, project string) (MergedReview, error) {
	base, err := resolveBase(ctx, dir, project)
	if err != nil {
		return MergedReview{}, err
	}
	merged, truncated, err := mergedBranches(ctx, dir, base)
	if err != nil {
		return MergedReview{}, err
	}
	return MergedReview{Base: base, Fingerprint: fingerprintOf(base, merged), Truncated: truncated, Branches: merged}, nil
}

func mergedBranches(ctx context.Context, dir, base string) ([]MergedBranch, bool, error) {
	kept, err := sessiondiff.CheckedOutBranches(ctx, dir)
	if err != nil {
		return nil, false, err
	}
	kept = append(kept, strings.TrimPrefix(base, "origin/"))
	local, truncated, err := sessiondiff.LocalBranches(ctx, dir, base)
	if err != nil {
		return nil, false, err
	}
	var merged []MergedBranch
	for _, branch := range local {
		if !branch.IsMerged() || slices.Contains(kept, branch.Name) {
			continue
		}
		measured, found, measureErr := sessiondiff.BranchDistance(ctx, dir, base, branch.Name)
		if measureErr != nil {
			return nil, false, measureErr
		}
		if found {
			merged = append(merged, MergedBranch{Name: branch.Name, Commit: measured.Commit})
		}
	}
	slices.SortFunc(merged, func(a, b MergedBranch) int { return strings.Compare(a.Name, b.Name) })
	return merged, truncated, nil
}

func (i *Inventory) prune(ctx context.Context, dir string, branch MergedBranch) (bool, KeptReason, error) {
	err := sessiondiff.DeleteBranch(ctx, dir, branch.Name, branch.Commit)
	if errors.Is(err, sessiondiff.ErrBranchMoved) {
		return false, KeptMoved, nil
	}
	if err != nil {
		return false, 0, err
	}
	return i.settle(ctx, dir, branch)
}

func (i *Inventory) settle(ctx context.Context, dir string, branch MergedBranch) (bool, KeptReason, error) {
	checkedOut, err := isCheckedOut(ctx, dir, branch.Name)
	if err != nil || !checkedOut {
		return err == nil, 0, err
	}
	err = sessiondiff.RestoreBranch(ctx, dir, branch.Name, branch.Commit)
	if errors.Is(err, sessiondiff.ErrBranchNotRestored) {
		i.log.Warn("worktree prune: a branch checked out in a worktree could not be restored, kept as not_restored", "ref", "refs/heads/"+branch.Name, "err", err)
		return false, KeptNotRestored, nil
	}
	if err != nil && !errors.Is(err, sessiondiff.ErrBranchExists) {
		return false, 0, err
	}
	return false, KeptCheckedOut, nil
}

func fingerprintOf(base string, branches []MergedBranch) string {
	var listing strings.Builder
	listing.WriteString(base + "\n")
	for _, branch := range branches {
		listing.WriteString(branch.Name + "\t" + branch.Commit + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}
