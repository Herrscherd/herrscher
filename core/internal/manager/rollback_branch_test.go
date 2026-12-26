package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type removalFailingWT struct{ *fakeWT }

func (removalFailingWT) RemoveAt(context.Context, string, string, bool) error {
	return errors.New("busy")
}

func TestRollbackDropsTheCreatedBranchAfterTheWorktreeIsRemoved(t *testing.T) {
	h, _, _, wt, _, _ := newTestHandler(t, "")
	created := worktree.BranchCreation{Branch: "feature/r", Start: "abc123"}

	h.rollbackWorkspace(localCtx(), wt, "/repo", "x", workspace{path: "/wt/x", created: created})

	if len(wt.removed) != 1 || len(wt.dropped) != 1 || wt.dropped[0] != created {
		t.Fatalf("removed %v dropped %+v, want the worktree removed then %+v dropped", wt.removed, wt.dropped, created)
	}
}

func TestRollbackKeepsTheBranchWhenTheWorktreeStaysOnDisk(t *testing.T) {
	h, _, _, wt, _, _ := newTestHandler(t, "")
	created := worktree.BranchCreation{Branch: "feature/r", Start: "abc123"}

	h.rollbackWorkspace(localCtx(), removalFailingWT{wt}, "/repo", "x", workspace{path: "/wt/x", created: created})

	if len(wt.dropped) != 0 {
		t.Fatalf("branch %+v dropped while its worktree is still on disk", wt.dropped)
	}
}
