package host

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func governedMemoryState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []organisation.Person{{ID: "sam", Identities: []string{"chat:1"}}, {ID: "lea", Identities: []string{"chat:2"}}} {
		if err := st.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "lea", projects.RoleRead, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "lead", Project: "shop", Repo: "api", Person: "lea"}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func recordAs(t *testing.T, st *state.State, principal authz.Principal) error {
	t.Helper()
	_, err := runMemoryAs(t, st, principal, "record", "--key", "k", "--kind", "note")
	return err
}

func TestAReadOnlyMemberSessionCannotRecordInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := recordAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"})
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member's session records: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAWriterSessionPassesTheProjectRoleCheck(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", projects.RoleWrite, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := recordAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}); errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("an write member's session was refused: %v", err)
	}
}

func TestAReadOnlyMemberCannotRecordIntoAGovernedMemoryProjectWhateverTheSessionProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "placed", Project: "open", Person: "lea", MemoryProject: "shop"}, nil); err != nil {
		t.Fatal(err)
	}
	err := recordAs(t, st, authz.Principal{ID: "chat:2", Session: "placed"})
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member recorded into the governed memory of a session placed elsewhere: err = %v", err)
	}
}

func TestAReadOnlyMemberRecordsIntoAnOpenMemoryProjectEvenInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "learns", Project: "shop", Person: "lea", MemoryProject: "open"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := recordAs(t, st, authz.Principal{ID: "chat:2", Session: "learns"}); errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a session whose memory is open was refused: %v", err)
	}
}

func TestAnUnlinkedDeviceCannotRecordInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := recordAs(t, st, authz.Principal{ID: "device:x"})
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device records: err = %v, want authz.ErrCallerUnlinked", err)
	}
}
