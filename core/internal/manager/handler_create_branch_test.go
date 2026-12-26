package manager

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

func TestSessionCreatePassesBranchToWorktree(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "beta", "branch", "feature/beta", "base", "session/alpha")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if wt.newBranch != "feature/beta" || wt.createdBase != "session/alpha" {
		t.Fatalf("branch %q base %q not plumbed to worktree", wt.newBranch, wt.createdBase)
	}
}

func TestSessionCreateWithoutBranchKeepsTheSessionBranch(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "gamma")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if wt.newBranch != "" {
		t.Fatalf("branch %q requested without --branch", wt.newBranch)
	}
}

func TestSessionCreateRefusesAnOptionLikeBranchName(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(localCtx(), args("name", "delta", "branch", "--detach"))
	if err == nil {
		t.Fatal("create accepted a branch name that is an option")
	}
	if len(wt.created) != 0 || wt.newBranch != "" {
		t.Fatalf("worktree touched for a refused branch: created %v branch %q", wt.created, wt.newBranch)
	}
}

func TestSessionCreateRefusesABranchForASharedSession(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(localCtx(), args("name", "epsilon", "branch", "feature/e", "shared", "true"))
	if err == nil || !strings.Contains(err.Error(), "feature/e") {
		t.Fatalf("create of a shared session with a branch: err = %v", err)
	}
	if len(wt.created) != 0 || wt.newBranch != "" {
		t.Fatalf("worktree touched for a shared session: created %v branch %q", wt.created, wt.newBranch)
	}
}

func TestSessionCreateRefusesABranchWithoutAProject(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(localCtx(), args("name", "zeta", "branch", "feature/z"))
	if !errors.Is(err, workplace.ErrBranchNeedsProject) {
		t.Fatalf("create without a project with a branch: err = %v, want ErrBranchNeedsProject", err)
	}
	if len(wt.created) != 0 || wt.newBranch != "" || len(wt.scratched) != 0 {
		t.Fatalf("worktree touched for a refused branch: created %v branch %q scratch %v", wt.created, wt.newBranch, wt.scratched)
	}
}
