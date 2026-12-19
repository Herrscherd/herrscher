package host

import (
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	nsWorktree       = "worktree"
	verbWorktreeList = "list"
)

func worktreeFamilyNode(messages *clitext.Messages, lang languageSource, store *state.State, worktrees *worktree.Worktreer, instanceID string, log *slog.Logger) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(nsWorktree, &failures), contracts.RoleViewer,
		worktreeListLeaf(cli.TreeName(verbWorktreeList, &failures), store, worktrees, instanceID, log),
		worktreeBranchesLeaf(cli.TreeName(verbWorktreeBranches, &failures), messages, lang, store),
		worktreeDeleteBranchLeaf(cli.TreeName(verbWorktreeDeleteBranch, &failures), messages, lang, store),
		worktreeAttachLeaf(cli.TreeName(verbWorktreeAttach, &failures), messages, lang, store, worktrees),
		worktreePruneLeaf(cli.TreeName(verbWorktreePrune, &failures), messages, lang, store, log),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
