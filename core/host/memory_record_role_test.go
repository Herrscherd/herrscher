package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func governedMemoryState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []state.Person{{ID: "sam", Identities: []string{"chat:1"}}, {ID: "lea", Identities: []string{"chat:2"}}} {
		if err := st.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProject(state.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "sam", state.ProjectRoleAdmin, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "lea", state.ProjectRoleRead, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "lead", Project: "shop", Repo: "api", Person: "lea"}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func recordAs(st *state.State, principal authz.Principal) error {
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	verb := mustCmd(memoryRecordVerb(newHostMessages(), clitext.NewMessages(), languageSource(func() i18n.Language { return i18n.English }), st))
	_, err := verb.Run(ctx, contracts.Input{Args: map[string]string{"key": "k", "kind": "note"}})
	return err
}

func TestAReadOnlyMemberSessionCannotRecordInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := recordAs(st, authz.Principal{ID: "chat:2", Session: "lead"})
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member's session records: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAWriterSessionPassesTheProjectRoleCheck(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", state.ProjectRoleWrite, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := recordAs(st, authz.Principal{ID: "chat:2", Session: "lead"}); errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("an write member's session was refused: %v", err)
	}
}

func TestAReadOnlyMemberCannotRecordIntoAGovernedMemoryProjectWhateverTheSessionProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(state.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "placed", Project: "open", Person: "lea", MemoryProject: "shop"}, nil); err != nil {
		t.Fatal(err)
	}
	err := recordAs(st, authz.Principal{ID: "chat:2", Session: "placed"})
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member recorded into the governed memory of a session placed elsewhere: err = %v", err)
	}
}

func TestAReadOnlyMemberRecordsIntoAnOpenMemoryProjectEvenInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(state.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "learns", Project: "shop", Person: "lea", MemoryProject: "open"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := recordAs(st, authz.Principal{ID: "chat:2", Session: "learns"}); errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a session whose memory is open was refused: %v", err)
	}
}

func TestAnUnlinkedDeviceCannotRecordInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := recordAs(st, authz.Principal{ID: "device:x"})
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device records: err = %v, want state.ErrCallerUnlinked", err)
	}
}
