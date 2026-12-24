package manager

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnUnlinkedDeviceCreatesASessionOnAnOpenProject(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if _, err := h.sessionCreateRun(asPrincipal("chat:9"), args("name", "demo", "project", "app")); err != nil {
		t.Fatalf("an unlinked device must create a session on an open project: %v", err)
	}
	if len(hs.wt.created) != 1 {
		t.Fatalf("the session must run on the project's host, created = %v", hs.wt.created)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("the created session is missing")
	}
	if sess.Person != "" {
		t.Fatalf("an unlinked device's session acts for %q, want no person", sess.Person)
	}
}

func TestAReservedUnverifiedLocalPrincipalIsUnlinkedOnAnOpenProject(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if _, err := h.sessionCreateRun(asPrincipal("unverified:local"), args("name", "demo", "project", "app")); err != nil {
		t.Fatalf("an unverified local principal must create a session on an open project: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("the created session is missing")
	}
	if sess.Person != "" {
		t.Fatalf("an unverified local principal acts for %q, want no person", sess.Person)
	}
}

func TestAGuestSessionCreatesASessionOnAnOpenProject(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "guest", Guest: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(asPrincipal(authz.SessionPrefix+"guest"), args("name", "demo", "project", "app")); err != nil {
		t.Fatalf("a guest session must create a session on an open project: %v", err)
	}
	if len(hs.wt.created) != 1 {
		t.Fatalf("the session must run on the project's host, created = %v", hs.wt.created)
	}
}

func TestAnEmptyPrincipalIsRefusedEvenOnAnOpenProject(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	_, err := h.sessionCreateRun(asPrincipal(""), args("name", "demo", "project", "app"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an empty principal must be refused: got %v", err)
	}
	if len(hs.wt.created) != 0 {
		t.Fatalf("a refused caller must not create a worktree, created = %v", hs.wt.created)
	}
}

func TestAnUnlinkedDeviceCannotCreateASessionOnAGovernedProject(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if err := st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("app", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(asPrincipal("chat:9"), args("name", "demo", "project", "app"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device on a governed project: got %v, want ErrCallerUnlinked", err)
	}
	if len(hs.wt.created) != 0 {
		t.Fatalf("a refused caller must not create a worktree, created = %v", hs.wt.created)
	}
}

func TestAGuestSessionCannotCreateASessionOnAGovernedProject(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if err := st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("app", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "guest", Guest: true}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(asPrincipal(authz.SessionPrefix+"guest"), args("name", "demo", "project", "app"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("a guest session on a governed project: got %v, want ErrCallerUnlinked", err)
	}
}

func TestAnUnlinkedDeviceSetsAnElementOfAnOpenProject(t *testing.T) {
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api")
	if _, err := h.projectElementRun(asPrincipal("chat:9"), args("project", "shop", "kind", "repo", "ref", "api", "visibility", "private")); err != nil {
		t.Fatalf("an unlinked device must set an element of an open project: %v", err)
	}
}

func TestAnUnlinkedDeviceCannotSetAnElementOfAGovernedProject(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	_, err := h.projectElementRun(asPrincipal("chat:9"), args("project", "shop", "kind", "repo", "ref", "api", "visibility", "private"))
	if !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device on a governed project: got %v, want ErrCallerUnlinked", err)
	}
}
