package host

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func newRecordedWorkspaces(t *testing.T) (string, recordedWorkspaces) {
	t.Helper()
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := store.SetWorkspace(root); err != nil {
		t.Fatal(err)
	}
	return root, recordedWorkspaces{store: store}
}

func recordSession(t *testing.T, workspaces recordedWorkspaces, sess state.Session) {
	t.Helper()
	sess.Person, sess.ChannelID = authz.LocalPersonID, "chan-"+sess.Name
	if err := workspaces.store.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRecordedWorkspacesPlacesOnlyValidNamesUnderTheRoot(t *testing.T) {
	root, workspaces := newRecordedWorkspaces(t)
	if got := workspaces.Root(); got != root {
		t.Fatalf("Root = %q, want %q", got, root)
	}
	if got, ok := workspaces.Folder("work"); !ok || got != filepath.Join(root, "work") {
		t.Fatalf("Folder(work) = %q, %v", got, ok)
	}
	for _, name := range []string{"", ".", "../work", "/etc", "a/b", ".hidden"} {
		if got, ok := workspaces.Folder(name); ok {
			t.Errorf("Folder(%q) = %q, want none", name, got)
		}
	}
}

func TestRecordedWorkspacesPlacesNothingWithoutAWorkspace(t *testing.T) {
	workspaces := recordedWorkspaces{store: state.NewState(filepath.Join(t.TempDir(), "state.json"))}
	if got, ok := workspaces.Folder("work"); ok || workspaces.Root() != "" {
		t.Fatalf("Folder(work) = %q, %v under root %q, want none", got, ok, workspaces.Root())
	}
}

func TestRecordedWorkspacesRefusesARepositoryTheProjectDoesNotHold(t *testing.T) {
	_, workspaces := newRecordedWorkspaces(t)
	if err := workspaces.store.AddProject(projects.Project{Name: "work", Repos: []string{"work", "site"}}); err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []worktree.Target{{Project: "work"}, {Project: "work", Repository: "site"}, {Project: "unrecorded", Repository: "other"}} {
		if err := workspaces.CheckRepository(allowed.Project, allowed.Repository); err != nil {
			t.Errorf("CheckRepository(%+v) = %v", allowed, err)
		}
	}
	if err := workspaces.CheckRepository("work", "other"); !errors.Is(err, projects.ErrRepoNotInProject) {
		t.Fatalf("err = %v, want the repository refused as outside the project", err)
	}
}

func TestRecordedWorkspacesListsTheProjectsWithTheirRepositories(t *testing.T) {
	_, workspaces := newRecordedWorkspaces(t)
	if err := workspaces.store.AddProject(projects.Project{Name: "work", Repos: []string{"site", "api"}}); err != nil {
		t.Fatal(err)
	}
	projects := workspaces.Projects()
	if len(projects) != 1 || projects[0].Name != "work" || !slices.Equal(projects[0].Repositories, []string{"site", "api"}) {
		t.Fatalf("projects = %+v", projects)
	}
}

func TestRecordedWorkspacesListsTheSessionsOfThisMachineOnly(t *testing.T) {
	_, workspaces := newRecordedWorkspaces(t)
	recordSession(t, workspaces, state.Session{Name: "here", Worktree: "/ws/work/here", Repo: "work"})
	recordSession(t, workspaces, state.Session{Name: "done", Worktree: "/ws/work/done", Archived: true})
	recordSession(t, workspaces, state.Session{Name: "away", Worktree: "/ws/work/away", Host: "box"})

	got := workspaces.Occupants()
	want := []worktree.Occupant{
		{Session: "here", Path: "/ws/work/here", Repository: "work"},
		{Session: "done", Path: "/ws/work/done", Archived: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("occupants = %+v, want %+v", got, want)
	}
}
