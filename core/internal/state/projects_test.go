package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestLoadStateWithoutSessionsCreatesNoProject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	must(t, NewState(path).Save())
	back, err := LoadState(path)
	must(t, err)
	if got := back.SnapshotProjects(); len(got) != 0 {
		t.Fatalf("projects = %+v, want none", got)
	}
}

func TestLoadStateKeepsAnExistingRepoOfASession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(projects.Project{Name: "neublox", Repos: []string{"api", "web"}}))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "web", ChannelID: "1"}, nil))

	back, err := LoadState(path)
	must(t, err)
	if sess, _ := back.FindSession("lead"); sess.Repo != "web" {
		t.Fatalf("repo = %q, want the recorded web", sess.Repo)
	}
	if got := back.SnapshotProjects(); len(got) != 1 || !slices.Equal(got[0].Repos, []string{"api", "web"}) {
		t.Fatalf("projects = %+v, the existing project must stay as it was", got)
	}
}

func TestAddProjectRefusesANameAlreadyTaken(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddProject(projects.Project{Name: "neublox", Repos: []string{"api"}}))
	if err := s.AddProject(projects.Project{Name: "neublox"}); !errors.Is(err, projects.ErrExists) {
		t.Fatalf("second add = %v, want ErrExists", err)
	}
	if got, _ := s.FindProject("neublox"); !slices.Equal(got.Repos, []string{"api"}) {
		t.Fatalf("project = %+v, must stay as it was", got)
	}
}

func TestAddAndRemoveProjectRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(projects.Project{Name: "neublox"}))
	must(t, s.AddProjectRepo("neublox", "api", authz.PersonActor("")))
	must(t, s.AddProjectRepo("neublox", "web", authz.PersonActor("")))

	if err := s.AddProjectRepo("neublox", "api", authz.PersonActor("")); !errors.Is(err, projects.ErrRepoListed) {
		t.Fatalf("repeat add = %v, want ErrRepoListed", err)
	}
	if err := s.AddProjectRepo("ghost", "api", authz.PersonActor("")); !errors.Is(err, projects.ErrUnknown) {
		t.Fatalf("add to unknown project = %v, want ErrUnknown", err)
	}

	must(t, s.RemoveProjectRepo("neublox", "api", authz.PersonActor("")))
	if err := s.RemoveProjectRepo("neublox", "api", authz.PersonActor("")); !errors.Is(err, projects.ErrRepoNotInProject) {
		t.Fatalf("remove of an absent repo = %v, want ErrRepoNotInProject", err)
	}

	back, err := LoadState(path)
	must(t, err)
	if got, _ := back.FindProject("neublox"); !slices.Equal(got.Repos, []string{"web"}) {
		t.Fatalf("repos after remove = %+v, want [web]", got.Repos)
	}
}

func TestSetSessionProjectMovesOnlyTheProjectAndRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(projects.Project{Name: "platform", Repos: []string{"api"}}))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "api", Worktree: "/wt/api/lead", Dir: "/wt/api/lead", ChannelID: "1"}, nil))
	changed, err := s.SetSessionProject("lead", "platform", "api", authz.PersonActor(""))
	must(t, err)
	if !changed {
		t.Fatal("a move to another project must report a change")
	}
	again, err := s.SetSessionProject("lead", "platform", "api", authz.PersonActor(""))
	must(t, err)
	if again {
		t.Fatal("a move to the same project must report no change")
	}

	back, err := LoadState(path)
	must(t, err)
	sess, _ := back.FindSession("lead")
	if sess.Project != "platform" || sess.Repo != "api" {
		t.Fatalf("project=%q repo=%q, want platform and api", sess.Project, sess.Repo)
	}
	if sess.Worktree != "/wt/api/lead" || sess.Dir != "/wt/api/lead" {
		t.Fatalf("worktree=%q dir=%q, must stay where they were", sess.Worktree, sess.Dir)
	}
}

func TestSetSessionProjectRefusesARepoRemovedFromTheProject(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddProject(projects.Project{Name: "platform", Repos: []string{"api", "web"}}))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "neublox", ChannelID: "1"}, nil))
	must(t, s.RemoveProjectRepo("platform", "web", authz.PersonActor("")))

	if _, err := s.SetSessionProject("lead", "platform", "web", authz.PersonActor("")); !errors.Is(err, projects.ErrRepoNotInProject) {
		t.Fatalf("err = %v, want ErrRepoNotInProject", err)
	}
	if sess, _ := s.FindSession("lead"); sess.Project != "neublox" || sess.Repo != "neublox" {
		t.Fatalf("project=%q repo=%q after a refused move, want neublox and neublox", sess.Project, sess.Repo)
	}
}

func TestSetSessionProjectRefusesAnUnknownProject(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "api", ChannelID: "1"}, nil))

	if _, err := s.SetSessionProject("lead", "ghost", "api", authz.PersonActor("")); !errors.Is(err, projects.ErrUnknown) {
		t.Fatalf("err = %v, want ErrUnknown", err)
	}
}

func TestSetSessionProjectRefusesAnUnknownSession(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := s.SetSessionProject("ghost", "neublox", "api", authz.PersonActor("")); !errors.Is(err, errNoSession) {
		t.Fatalf("err = %v, want errNoSession", err)
	}
}

func sameProjects(got, want []projects.Project) bool {
	if len(got) != len(want) {
		return false
	}
	for idx := range got {
		if got[idx].Name != want[idx].Name || !slices.Equal(got[idx].Repos, want[idx].Repos) {
			return false
		}
	}
	return true
}

func TestProjectMutationsRollBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddProject(projects.Project{Name: "neublox", Repos: []string{"api"}}))
	before := s.SnapshotProjects()
	s.write = failEveryWrite

	steps := map[string]func() error{
		"add project": func() error { return s.AddProject(projects.Project{Name: "platform"}) },
		"add repo":    func() error { return s.AddProjectRepo("neublox", "web", authz.PersonActor("")) },
		"remove repo": func() error { return s.RemoveProjectRepo("neublox", "api", authz.PersonActor("")) },
		"add session": func() error {
			return s.AddSessionInSlot(Session{Name: "lead", Project: "platform", ChannelID: "9"}, nil)
		},
	}
	for name, step := range steps {
		if err := step(); err == nil {
			t.Fatalf("%s: a failed write must surface", name)
		}
		if got := s.SnapshotProjects(); !sameProjects(got, before) {
			t.Fatalf("%s: projects = %+v after a failed write, want %+v", name, got, before)
		}
	}
}

func TestSetSessionProjectRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddProject(projects.Project{Name: "platform", Repos: []string{"api"}}))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "api", ChannelID: "1"}, nil))
	s.write = failEveryWrite

	if _, err := s.SetSessionProject("lead", "platform", "api", authz.PersonActor("")); err == nil {
		t.Fatal("a failed write must surface")
	}
	if sess, _ := s.FindSession("lead"); sess.Project != "neublox" || sess.Repo != "api" {
		t.Fatalf("project=%q repo=%q after a failed write, want neublox and api", sess.Project, sess.Repo)
	}
}

func TestAddSessionRegistersItsProjectWithItsIdentifier(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "neublox", Repo: "neublox", ChannelID: "1"}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "bob", Project: "neublox", Repo: "neublox", ChannelID: "2"}, nil))

	projects := s.SnapshotProjects()
	if len(projects) != 1 || projects[0].Name != "neublox" || projects[0].ID == "" {
		t.Fatalf("projects = %+v, want one project neublox with an identifier", projects)
	}
	for _, name := range []string{"lead", "bob"} {
		if sess, _ := s.FindSession(name); sess.ProjectID != projects[0].ID {
			t.Fatalf("session %s carries project identifier %q, want %q", name, sess.ProjectID, projects[0].ID)
		}
	}
}
