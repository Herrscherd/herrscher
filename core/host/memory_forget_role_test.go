package host

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func forgetAs(t *testing.T, st *state.State, principal authz.Principal) error {
	t.Helper()
	_, err := runMemoryAs(t, st, principal, "forget", "--key", "k")
	return err
}

func unlinkAs(t *testing.T, st *state.State, principal authz.Principal) error {
	t.Helper()
	_, err := runMemoryAs(t, st, principal, "unlink", "--from", "a", "--to", "b")
	return err
}

func TestAReadOnlyMemberCannotForgetInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := forgetAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}); !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member forgot in a governed project: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAReadOnlyMemberCannotUnlinkInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := unlinkAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}); !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member unlinked in a governed project: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAWriterPassesTheRoleCheckToForgetAndUnlink(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", projects.RoleWrite, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	principal := authz.Principal{ID: "chat:2", Session: "lead"}
	if err := forgetAs(t, st, principal); errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("an write member was refused forget: %v", err)
	}
	if err := unlinkAs(t, st, principal); errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("an write member was refused unlink: %v", err)
	}
}

func TestAReadOnlyMemberForgetsInAnOpenMemoryProjectEvenInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "learns", Project: "shop", Person: "lea", MemoryProject: "open"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := forgetAs(t, st, authz.Principal{ID: "chat:2", Session: "learns"}); errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a session whose memory is open was refused forget: %v", err)
	}
}
