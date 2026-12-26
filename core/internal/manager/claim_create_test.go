package manager

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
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
	if err := h.st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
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
	if !errors.Is(err, workplace.ErrTaken) {
		t.Fatalf("err = %v, want %v", err, workplace.ErrTaken)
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

type gatedChannelAdmin struct {
	*fakeChannelAdmin

	entered chan struct{}
	release chan struct{}
}

func (g *gatedChannelAdmin) CreateUnder(ctx context.Context, parentID, name string) (string, error) {
	close(g.entered)
	<-g.release
	return g.fakeChannelAdmin.CreateUnder(ctx, parentID, name)
}

type handlerWorkspaces struct {
	h    *Handler
	root string
}

func (w handlerWorkspaces) Root() string { return w.root }

func (w handlerWorkspaces) Folder(name string) (string, bool) {
	if !projects.ValidName(name) {
		return "", false
	}
	return projects.RepoDirectory(w.root, name), true
}

func (w handlerWorkspaces) CheckRepository(string, string) error { return nil }

func (w handlerWorkspaces) Projects() []worktree.Project {
	return []worktree.Project{{Name: "app"}}
}

func (w handlerWorkspaces) Occupants() []worktree.Occupant {
	sessions := w.h.st.SnapshotSessions()
	occupants := make([]worktree.Occupant, 0, len(sessions))
	for index := range sessions {
		sess := &sessions[index]
		occupants = append(occupants, worktree.Occupant{Session: sess.Name, Path: sess.Worktree, Repository: sess.RepoName(), Archived: sess.Archived})
	}
	return occupants
}

func TestADeleteWhileACreateIsStoppedBeforeRecordingIsRefused(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	gate := &gatedChannelAdmin{fakeChannelAdmin: &fakeChannelAdmin{}, entered: make(chan struct{}), release: make(chan struct{})}
	h.homes = homesOf(home.Needs{Home: gate})
	created := make(chan error, 1)
	go func() {
		_, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app"))
		created <- err
	}()
	select {
	case <-gate.entered:
	case err := <-created:
		t.Fatalf("create ended before opening its channel: %v", err)
	}

	path := wt.Path(project, "alpha")
	inventory := worktree.NewInventory(worktree.InventoryNeeds{Workspaces: handlerWorkspaces{h: h, root: filepath.Dir(project)}, Checkouts: wt, Log: slog.Default()})
	err := inventory.DeleteWorktree(localCtx(), path, true)
	var refused *worktree.RefusedError
	if !errors.As(err, &refused) || refused.Refusal != worktree.RefusedReserved {
		t.Fatalf("delete during the create: err = %v, want a refusal %v", err, worktree.RefusedReserved)
	}

	close(gate.release)
	if err := <-created; err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("the refused delete removed the worktree folder: %v", statErr)
	}
	if _, found := h.st.FindSession("alpha"); !found {
		t.Fatal("the create did not record session alpha")
	}
}

func TestAResumeIsRefusedWhileAnotherProcessHoldsTheArchivedWorkdir(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	path := wt.Path(project, "gone")
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gone", Worktree: path, Dir: path, Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	claim, err := wt.Claim(path)
	if err != nil {
		t.Fatal(err)
	}
	defer claim.Release()

	_, err = h.sessionResumeRun(localCtx(), args("name", "gone"))
	if !errors.Is(err, workplace.ErrTaken) {
		t.Fatalf("resume err = %v, want %v before the missing folder is checked", err, workplace.ErrTaken)
	}
	if sess, _ := h.st.FindSession("gone"); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
}

func TestAPlacementThatFailsAfterClaimingGivesTheClaimBack(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app", "agent", "revue")); err == nil {
		t.Fatal("a create with an unknown agent must fail")
	}
	claim, err := wt.Claim(wt.Path(project, "alpha"))
	if err != nil {
		t.Fatalf("the failed create kept its claim: %v", err)
	}
	claim.Release()
}

func TestAnOpenProjectGivesItsFolderClaimBackOnceAttached(t *testing.T) {
	h, wt, project := projectRepoHandler(t)
	addProjectFixture(t, h.st, "app", "app")
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatalf("create demo: %v", err)
	}
	if _, err := h.sessionOpenProjectRun(localCtx(), args("name", "demo", "project", "app")); err != nil {
		t.Fatalf("open demo in app: %v", err)
	}
	claim, err := wt.Claim(wt.Path(project, "demo"))
	if err != nil {
		t.Fatalf("the folder of an opened project stayed claimed: %v", err)
	}
	claim.Release()
}
