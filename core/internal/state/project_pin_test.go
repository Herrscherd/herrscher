package state

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestSetProjectPinnedPersistsAndPins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddSessionInSlot(Session{Name: "main", MemoryProject: "herrscher"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectPinned("main", "neublox"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := reloaded.FindSession("main")
	if got.MemoryProject != "neublox" || !got.ProjectPinned {
		t.Fatalf("MemoryProject=%q ProjectPinned=%v, want neublox/true", got.MemoryProject, got.ProjectPinned)
	}
}

func TestSetProjectPinnedUnknownSessionIsNoop(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.SetProjectPinned("ghost", "x"); err != nil {
		t.Fatalf("unknown session must be a silent no-op, got %v", err)
	}
}

func TestSetProjectPinnedUnchangedIsNoop(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main", MemoryProject: "neublox", ProjectPinned: true}, nil))
	if err := s.SetProjectPinned("main", "neublox"); err != nil {
		t.Fatalf("an already-settled project must be a no-op, got %v", err)
	}
}

func TestMemoryRootsPreferTheMemoryFields(t *testing.T) {
	for _, tc := range []struct {
		name           string
		sess           Session
		project, agent string
	}{
		{"memory roots win", Session{Project: "placed", Agent: "worker", MemoryProject: "learned", MemoryAgent: "tui"}, "learned", "tui"},
		{"placement is the fallback", Session{Project: "placed", Agent: "worker"}, "placed", "worker"},
		{"nothing set", Session{}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, agent := tc.sess.MemoryRoots()
			if project != tc.project || agent != tc.agent {
				t.Fatalf("MemoryRoots() = %q, %q; want %q, %q", project, agent, tc.project, tc.agent)
			}
		})
	}
}

func TestSetProjectPinnedRefusesAReaderOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "main", Person: "bob", MemoryProject: "open"}, nil))
	if err := st.SetProjectPinned("main", "herrscher"); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a reader pinned the session to a governed project: err = %v, want ErrRole", err)
	}
	got, _ := st.FindSession("main")
	if got.MemoryProject != "open" || got.ProjectPinned {
		t.Fatalf("refused pin changed the session: MemoryProject=%q ProjectPinned=%v", got.MemoryProject, got.ProjectPinned)
	}
}

func TestSetProjectPinnedAdmitsAWriterOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "main", Person: "bob", MemoryProject: "open"}, nil))
	if err := st.SetProjectPinned("main", "herrscher"); err != nil {
		t.Fatalf("a writer was refused: %v", err)
	}
}

func TestTheMemoryRoleCheckFollowsTheMemoryProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}))
	must(t, st.AddSessionInSlot(Session{Name: "placed", Project: "open", Person: "bob", MemoryProject: "herrscher"}, nil))
	must(t, st.AddSessionInSlot(Session{Name: "learns", Project: "herrscher", Person: "bob", MemoryProject: "open"}, nil))
	if err := st.RequireSessionMemoryRole("placed", authz.PersonActor("bob"), projects.RoleWrite); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a reader wrote the governed memory of a session placed elsewhere: err = %v", err)
	}
	if err := st.RequireSessionMemoryRole("learns", authz.PersonActor("bob"), projects.RoleWrite); err != nil {
		t.Fatalf("an open memory project refused bob: %v", err)
	}
}

func TestAGuestSessionCannotPinAGovernedProjectOnTheLocalPersonsRights(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", authz.LocalPersonID, projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "main", Person: authz.LocalPersonID, Guest: true, MemoryProject: "open"}, nil))
	if err := st.SetProjectPinned("main", "herrscher"); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("a guest session pinned a governed project on the local person's rights: err = %v, want ErrCallerUnlinked", err)
	}
	got, _ := st.FindSession("main")
	if got.MemoryProject != "open" || got.ProjectPinned {
		t.Fatalf("refused pin changed the guest session: MemoryProject=%q ProjectPinned=%v", got.MemoryProject, got.ProjectPinned)
	}
}

func TestTheLocalPersonsSessionKeepsItsPinRight(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", authz.LocalPersonID, projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "main", Person: authz.LocalPersonID, MemoryProject: "open"}, nil))
	if err := st.SetProjectPinned("main", "herrscher"); err != nil {
		t.Fatalf("the local person's session was refused: %v", err)
	}
}
