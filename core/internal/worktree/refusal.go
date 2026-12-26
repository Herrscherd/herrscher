package worktree

import (
	"slices"
	"strconv"
)

// Refusal says why an [Inventory] will not do what it was asked.
type Refusal string

// Refusals of an [Inventory].
const (
	RefusedProject         Refusal = "no such project in the workspace"
	RefusedProjectFolder   Refusal = "the project folder is not a git repository"
	RefusedRepository      Refusal = "not a git repository of the workspace"
	RefusedOutside         Refusal = "the repository is outside the workspace"
	RefusedBranchName      Refusal = "not a valid branch name"
	RefusedUnknownBranch   Refusal = "not a local branch"
	RefusedBranchExists    Refusal = "the branch already exists"
	RefusedCheckedOut      Refusal = "the branch is checked out"
	RefusedNotMerged       Refusal = "the branch is not merged"
	RefusedMoved           Refusal = "the branch moved before its deletion"
	RefusedNoBase          Refusal = "the repository has no default branch"
	RefusedStaleBase       Refusal = "the default branch of the repository is stale"
	RefusedPartialReview   Refusal = "the review does not hold every branch"
	RefusedUnconfirmedPlan Refusal = "the review changed since it was read"
	RefusedWorktreePath    Refusal = "not a worktree that the worktree list gives"
	RefusedOccupied        Refusal = "the worktree is held by a session"
	RefusedBrokenWorktree  Refusal = "the folder is not a worktree git reads"
	RefusedOrphanCommit    Refusal = "HEAD is a commit that no branch or tag reaches"
	RefusedUncommitted     Refusal = "the worktree has uncommitted changes"
	RefusedReserved        Refusal = "a session is being placed on the worktree right now"
	RefusedForbidden       Refusal = "the branch is forbidden to agents by the worktree rules of the project"
)

// RefusedError is a [Refusal] and what it is about: a project, a repository, a branch or a path, the session holding a
// worktree, or the fingerprint to confirm for [RefusedUnconfirmedPlan].
type RefusedError struct {
	Refusal Refusal
	Subject string
}

func (e *RefusedError) Error() string {
	return strconv.Quote(e.Subject) + ": " + string(e.Refusal)
}

func refuse(refusal Refusal, subject string) error {
	return &RefusedError{Refusal: refusal, Subject: subject}
}

func refusalNamed(value string) (Refusal, bool) {
	refusal := Refusal(value)
	return refusal, slices.Contains([]Refusal{RefusedOccupied, RefusedWorktreePath, RefusedBrokenWorktree, RefusedOrphanCommit, RefusedUncommitted, RefusedReserved}, refusal)
}
