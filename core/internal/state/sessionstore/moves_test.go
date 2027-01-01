package sessionstore_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type hostRestarts struct {
	hosts []string
}

func (r *hostRestarts) RestartWithin(sess supervisor.Session, _ time.Duration) error {
	r.hosts = append(r.hosts, sess.Host)
	return nil
}

func storeMoving(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "spare", SSH: "me@spare", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	alpha := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, ResumeToken: "tok", Worktree: "/wt/origin", Project: "demo", Repo: "demo"}
	if err := st.AddSessionInSlot(alpha, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestASettledSessionRestartsWhereItIsRecorded(t *testing.T) {
	st := storeMoving(t)
	restarted := &hostRestarts{}
	seat := sessionstore.Moving{Store: st, Restarter: restarted}
	if err := seat.Settle("alpha", relocation.Place{Host: "spare", Worktree: "/srv/work/moved", ResumeToken: "tok"}); err != nil {
		t.Fatal(err)
	}
	if err := seat.Restart("alpha"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restarted.hosts, []string{"spare"}) {
		t.Fatalf("restarts = %v, want the host the session is recorded on", restarted.hosts)
	}
	moved, err := seat.Find("alpha")
	if err != nil {
		t.Fatal(err)
	}
	want := relocation.Session{Name: "alpha", Host: "spare", Project: "demo", Repo: "demo", Worktree: "/srv/work/moved", RunDir: "/srv/work/moved", Backend: backendfixture.Kind, ResumeToken: "tok"}
	if moved != want {
		t.Fatalf("session = %+v, want %+v", moved, want)
	}
}

func TestASessionThatVanishedIsNotRestarted(t *testing.T) {
	st := storeMoving(t)
	if _, err := st.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}
	restarted := &hostRestarts{}
	err := sessionstore.Moving{Store: st, Restarter: restarted}.Restart("alpha")
	if _, found := errors.AsType[*roster.NotFoundError](err); !found {
		t.Fatalf("err = %v, want a *roster.NotFoundError for the session that vanished", err)
	}
	if len(restarted.hosts) != 0 {
		t.Fatalf("restarts = %v, nothing may restart a session that is not there", restarted.hosts)
	}
}

func governedStore(t *testing.T) *state.State {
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

func checkWriterAs(t *testing.T, st *state.State, principal authz.Principal, session string) error {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), principal)
	return sessionstore.Moving{Store: st}.CheckWriter(ctx, session)
}

func TestAReadOnlySessionCannotBeMovedInAGovernedProject(t *testing.T) {
	st := governedStore(t)
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, "lead")
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire session moves: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAWriterSessionMayBeMovedInAGovernedProject(t *testing.T) {
	st := governedStore(t)
	if err := st.SetProjectMemberRole("shop", "lea", projects.RoleWrite, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:2", Session: "lead"}, "lead"); err != nil {
		t.Fatalf("an write session refused: err = %v", err)
	}
}

func TestAnAdminMayMoveAReadOnlySessionOfAGovernedProject(t *testing.T) {
	st := governedStore(t)
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:1"}, "lead"); err != nil {
		t.Fatalf("an admin acting on a lire session is refused: err = %v", err)
	}
}

func TestAReadOnlyPersonCannotMoveAnotherPersonsSession(t *testing.T) {
	st := governedStore(t)
	if err := st.AddSessionInSlot(state.Session{Name: "other", Project: "shop", Repo: "api", Person: "sam"}, nil); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:2"}, "other")
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire person moves another session: err = %v, want projects.ErrSessionRole", err)
	}
}

func TestAnUnlinkedCallerCannotMoveASessionOfAGovernedProject(t *testing.T) {
	st := governedStore(t)
	err := checkWriterAs(t, st, authz.Principal{ID: "chat:9"}, "lead")
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked caller moves a session: err = %v, want authz.ErrCallerUnlinked", err)
	}
}

func TestASessionWithoutAPersonIsNotAWriterOfAGovernedProject(t *testing.T) {
	st := governedStore(t)
	if err := st.AddSessionInSlot(state.Session{Name: "orphan", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.SessionPrincipal("orphan"), "orphan")
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("a session without a person moves: err = %v, want authz.ErrCallerUnlinked", err)
	}
}

func TestASessionOutsideAProjectNeedsNoRoleToBeMoved(t *testing.T) {
	st := governedStore(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "loose", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := checkWriterAs(t, st, authz.Principal{ID: "chat:9", Session: "loose"}, "loose"); err != nil {
		t.Fatalf("a session without a project is refused: err = %v", err)
	}
}

func TestASessionWithoutAPersonIsUnlinkedEvenForTheLocalAdminOfAGovernedProject(t *testing.T) {
	st := governedStore(t)
	if err := st.AddProjectMember("shop", authz.LocalPersonID, projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "orphan", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	err := checkWriterAs(t, st, authz.SessionPrincipal("orphan"), "orphan")
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("a session without a person acts for the local admin: err = %v, want authz.ErrCallerUnlinked", err)
	}
}
