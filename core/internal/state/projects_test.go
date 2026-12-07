package state

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"testing"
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

func TestLoadStateBackfillsOneProjectPerSessionProject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSession(Session{Name: "lead", Project: "neublox", ChannelID: "1"}))
	must(t, s.AddSession(Session{Name: "bob", Project: "neublox", ChannelID: "2"}))
	must(t, s.AddSession(Session{Name: "solo", Project: "api", ChannelID: "3"}))
	must(t, s.AddSession(Session{Name: "scratch", ChannelID: "4"}))

	back, err := LoadState(path)
	must(t, err)

	want := []Project{{Name: "neublox", Repos: []string{"neublox"}}, {Name: "api", Repos: []string{"api"}}}
	if got := back.SnapshotProjects(); !sameProjects(got, want) {
		t.Fatalf("projects = %+v, want %+v", got, want)
	}
	for _, name := range []string{"lead", "bob", "solo"} {
		sess, _ := back.FindSession(name)
		if sess.Repo != sess.Project {
			t.Fatalf("session %q repo = %q, want its project %q", name, sess.Repo, sess.Project)
		}
	}
	if sess, _ := back.FindSession("scratch"); sess.Repo != "" {
		t.Fatalf("a session without project got repo %q, want none", sess.Repo)
	}
}

func TestLoadStateMigrationIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	must(t, NewState(path).AddSession(Session{Name: "lead", Project: "neublox", ChannelID: "1"}))

	if _, err := LoadState(path); err != nil {
		t.Fatal(err)
	}
	first := mustRead(t, path)
	second, err := LoadState(path)
	must(t, err)
	if !bytes.Equal(first, mustRead(t, path)) {
		t.Fatal("a second load rewrote the file")
	}
	if got := second.SnapshotProjects(); len(got) != 1 || got[0].Name != "neublox" {
		t.Fatalf("projects after second load = %+v", got)
	}
}

func TestLoadStateKeepsAnExistingRepoOfASession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(Project{Name: "neublox", Repos: []string{"api", "web"}}))
	must(t, s.AddSession(Session{Name: "lead", Project: "neublox", Repo: "web", ChannelID: "1"}))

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
	must(t, s.AddProject(Project{Name: "neublox", Repos: []string{"api"}}))
	if err := s.AddProject(Project{Name: "neublox"}); !errors.Is(err, ErrProjectExists) {
		t.Fatalf("second add = %v, want ErrProjectExists", err)
	}
	if got, _ := s.FindProject("neublox"); !slices.Equal(got.Repos, []string{"api"}) {
		t.Fatalf("project = %+v, must stay as it was", got)
	}
}

func TestAddAndRemoveProjectRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(Project{Name: "neublox"}))
	must(t, s.AddProjectRepo("neublox", "api"))
	must(t, s.AddProjectRepo("neublox", "web"))

	if err := s.AddProjectRepo("neublox", "api"); !errors.Is(err, ErrRepoListed) {
		t.Fatalf("repeat add = %v, want ErrRepoListed", err)
	}
	if err := s.AddProjectRepo("ghost", "api"); !errors.Is(err, ErrNoProject) {
		t.Fatalf("add to unknown project = %v, want ErrNoProject", err)
	}

	must(t, s.RemoveProjectRepo("neublox", "api"))
	if err := s.RemoveProjectRepo("neublox", "api"); !errors.Is(err, ErrRepoNotListed) {
		t.Fatalf("remove of an absent repo = %v, want ErrRepoNotListed", err)
	}

	back, err := LoadState(path)
	must(t, err)
	if got, _ := back.FindProject("neublox"); !slices.Equal(got.Repos, []string{"web"}) {
		t.Fatalf("repos after remove = %+v, want [web]", got.Repos)
	}
}

func TestEnsureMonoProjectAddsOnlyWhenAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddProject(Project{Name: "neublox", Repos: []string{"api", "web"}}))

	added, err := s.EnsureMonoProject("neublox")
	must(t, err)
	if added {
		t.Fatal("an existing project must not be replaced by a mono-repo one")
	}
	added, err = s.EnsureMonoProject("api")
	must(t, err)
	if !added {
		t.Fatal("an unknown name must become a mono-repo project")
	}
	if got, _ := s.FindProject("api"); !slices.Equal(got.Repos, []string{"api"}) {
		t.Fatalf("mono-repo project = %+v", got)
	}
}

func TestSetSessionProjectMovesOnlyTheProjectAndRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSession(Session{Name: "lead", Project: "neublox", Repo: "api", Worktree: "/wt/api/lead", Dir: "/wt/api/lead", ChannelID: "1"}))
	must(t, s.SetSessionProject("lead", "platform", "api"))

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

func TestSetSessionProjectRefusesAnUnknownSession(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.SetSessionProject("ghost", "neublox", "api"); !errors.Is(err, errNoSession) {
		t.Fatalf("err = %v, want errNoSession", err)
	}
}

func sameProjects(got, want []Project) bool {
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
