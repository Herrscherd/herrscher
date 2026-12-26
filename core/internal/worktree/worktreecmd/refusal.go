package worktreecmd

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

// Explain returns err in the words of lang when it is a [*worktree.RefusedError], which it still wraps, and err itself
// otherwise.
func Explain(messages *clitext.Messages, lang i18n.Language, err error) error {
	refused, ok := errors.AsType[*worktree.RefusedError](err)
	if !ok {
		return err
	}
	key, param := phraseOf(refused.Refusal)
	if key == "" {
		return err
	}
	if param == "" {
		return messages.Failure(lang, refused, key, nil)
	}
	return messages.Failure(lang, refused, key, clitext.Params{param: termpaint.Escape(refused.Subject).String()})
}

func phraseOf(refusal worktree.Refusal) (clitext.Key, string) {
	switch refusal {
	case worktree.RefusedProject:
		return clitext.WorktreeBranchesProject, clitext.ParamName
	case worktree.RefusedProjectFolder:
		return clitext.WorktreeBranchesNotRepo, clitext.ParamName
	case worktree.RefusedRepository:
		return clitext.WorktreeBranchesRepoNotRepo, clitext.ParamName
	case worktree.RefusedOutside:
		return clitext.WorktreeBranchesOutside, clitext.ParamName
	case worktree.RefusedBranchName:
		return clitext.WorktreeBranchBadName, clitext.ParamName
	case worktree.RefusedBranchExists:
		return clitext.WorktreeBranchExists, clitext.ParamBranch
	case worktree.RefusedUnknownBranch:
		return clitext.WorktreeBranchUnknown, clitext.ParamName
	case worktree.RefusedCheckedOut:
		return clitext.WorktreeDeleteBranchCheckedOut, clitext.ParamName
	case worktree.RefusedNotMerged:
		return clitext.WorktreeDeleteBranchNotMerged, clitext.ParamName
	case worktree.RefusedMoved:
		return clitext.WorktreeDeleteBranchMoved, clitext.ParamName
	case worktree.RefusedNoBase:
		return clitext.WorktreeDeleteBranchNoBase, clitext.ParamName
	case worktree.RefusedStaleBase:
		return clitext.WorktreeBaseStale, clitext.ParamName
	case worktree.RefusedPartialReview:
		return clitext.WorktreePruneTruncated, ""
	case worktree.RefusedUnconfirmedPlan:
		return clitext.WorktreePruneUnconfirmed, clitext.ParamValue
	case worktree.RefusedWorktreePath:
		return clitext.WorktreeDeletePathRefused, clitext.ParamPath
	case worktree.RefusedOccupied:
		return clitext.WorktreeDeleteOccupied, clitext.ParamName
	case worktree.RefusedBrokenWorktree:
		return clitext.WorktreeDeleteBroken, clitext.ParamPath
	case worktree.RefusedOrphanCommit:
		return clitext.WorktreeDeleteOrphan, clitext.ParamValue
	case worktree.RefusedUncommitted:
		return clitext.WorktreeUncommitted, clitext.ParamName
	case worktree.RefusedReserved:
		return clitext.WorktreeDeleteReserved, clitext.ParamPath
	case worktree.RefusedForbidden:
		return clitext.WorktreeBranchForbidden, clitext.ParamName
	}
	return "", ""
}
