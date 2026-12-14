package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func checkWriterAs(t *testing.T, st *state.State, principal authz.Principal, session string) error {
	t.Helper()
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	sess, ok := st.FindSession(session)
	if !ok {
		t.Fatalf("session %q missing", session)
	}
	return moveDeps{store: st}.checkWriter(ctx, sess)
}

func TestAReadOnlySessionCannotBeMovedInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, "lead")
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire session moves: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAWriterSessionMayBeMovedInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", state.ProjectRoleWrite, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, "lead"); err != nil {
		t.Fatalf("an write session refused: err = %v", err)
	}
}

func TestAnAdminMayMoveAReadOnlySessionOfAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:1"}, "lead"); err != nil {
		t.Fatalf("an admin acting on a lire session is refused: err = %v", err)
	}
}

func TestAReadOnlyPersonCannotMoveAnotherPersonsSession(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddSession(state.Session{Name: "other", Project: "shop", Repo: "api", Person: "sam"}); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:2"}, "other")
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire person moves another session: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAnUnlinkedCallerCannotMoveASessionOfAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:9"}, "lead")
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("an unlinked caller moves a session: err = %v, want state.ErrCallerUnlinked", err)
	}
}

func TestASessionWithoutAPersonIsNotAWriterOfAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddSession(state.Session{Person: state.LocalPersonID, Name: "orphan", Project: "shop", Repo: "api"}); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.SessionPrincipal("orphan"), "orphan")
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("a session without a person moves: err = %v, want state.ErrCallerUnlinked", err)
	}
}

func TestASessionOutsideAProjectNeedsNoRoleToBeMoved(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddSession(state.Session{Person: state.LocalPersonID, Name: "loose", Repo: "api"}); err != nil {
		t.Fatal(err)
	}
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:9", Session: "loose"}, "loose"); err != nil {
		t.Fatalf("a session without a project is refused: err = %v", err)
	}
}

func TestASessionWithoutAPersonIsUnlinkedEvenForTheLocalAdminOfAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProjectMember("shop", state.LocalPersonID, state.ProjectRoleAdmin, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Person: state.LocalPersonID, Name: "orphan", Project: "shop", Repo: "api"}); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.SessionPrincipal("orphan"), "orphan")
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("a session without a person acts for the local admin: err = %v, want state.ErrCallerUnlinked", err)
	}
}
