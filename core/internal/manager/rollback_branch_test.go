package manager

import (
	"context"
	"errors"
	"strings"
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

	if err := h.rollbackWorkspace(localCtx(), wt, "/repo", "x", workspace{path: "/wt/x", created: created}); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	if len(wt.removed) != 1 || len(wt.dropped) != 1 || wt.dropped[0] != created {
		t.Fatalf("removed %v dropped %+v, want the worktree removed then %+v dropped", wt.removed, wt.dropped, created)
	}
}

func TestRollbackKeepsTheBranchWhenTheWorktreeStaysOnDisk(t *testing.T) {
	h, _, _, wt, _, _ := newTestHandler(t, "")
	created := worktree.BranchCreation{Branch: "feature/r", Start: "abc123"}

	err := h.rollbackWorkspace(localCtx(), removalFailingWT{wt}, "/repo", "x", workspace{path: "/wt/x", created: created})

	if len(wt.dropped) != 0 {
		t.Fatalf("branch %+v dropped while its worktree is still on disk", wt.dropped)
	}
	if err == nil || !strings.Contains(err.Error(), "feature/r") {
		t.Fatalf("rollback error = %v, want the kept branch named", err)
	}
}

type branchDropFailingWT struct{ *fakeWT }

func (branchDropFailingWT) DropBranch(context.Context, string, worktree.BranchCreation) (bool, error) {
	return false, errors.New("locked")
}

func TestRollbackSurfacesABranchThatCouldNotBeDeleted(t *testing.T) {
	h, _, _, wt, _, _ := newTestHandler(t, "")
	created := worktree.BranchCreation{Branch: "feature/r", Start: "abc123"}

	err := h.rollbackWorkspace(localCtx(), branchDropFailingWT{wt}, "/repo", "x", workspace{path: "/wt/x", created: created})

	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("rollback error = %v, want the branch deletion failure", err)
	}
}
