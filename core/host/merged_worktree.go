package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func retireMergedWorktree(inventory *worktree.Inventory, store *state.State) func(ctx context.Context, session string) error {
	return func(ctx context.Context, session string) error {
		if store.SessionWorktreeRules(session).AfterMergeRule() != worktreerules.AfterMergeDelete {
			return nil
		}
		sess, ok := store.FindSession(session)
		if !ok || sess.Host != "" {
			return nil
		}
		dir := sessionDir(sess)
		branch, err := currentBranch(ctx, dir)
		if err != nil {
			return err
		}
		return inventory.RetireMerged(ctx, worktree.Target{Project: store.SessionProjectName(session)}, dir, branch)
	}
}
