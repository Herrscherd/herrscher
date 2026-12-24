package manager

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func projectRepoHandler(t *testing.T) (*Handler, *worktree.Worktreer, string) {
	t.Helper()
	h, wt, repo := renamedSessionHandler(t)
	project := filepath.Join(repo, "app")
	if err := os.MkdirAll(project, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, gitArgs := range [][]string{
		{"init"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "--allow-empty", "-m", "init"},
	} {
		gitOutput(t, project, gitArgs...)
	}
	if err := h.st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	return h, wt, project
}

func TestACreateRefusesAWorktreePathAnotherProcessHolds(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	claim, err := wt.Claim(wt.Path(project, "alpha"))
	if err != nil {
		t.Fatal(err)
	}
	defer claim.Release()

	_, err = h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app"))
	if !errors.Is(err, ErrWorkspaceTaken) {
		t.Fatalf("err = %v, want %v", err, ErrWorkspaceTaken)
	}
	if _, statErr := os.Stat(wt.Path(project, "alpha")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the refused create touched the worktree folder: %v", statErr)
	}
	if _, found := h.st.FindSession("alpha"); found {
		t.Fatal("the refused create recorded a session alpha")
	}
}

func TestACreateGivesItsClaimBackOnceTheSessionIsRecorded(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	claim, err := wt.Claim(wt.Path(project, "alpha"))
	if err != nil {
		t.Fatalf("the claim of a recorded session stayed taken: %v", err)
	}
	claim.Release()
}
