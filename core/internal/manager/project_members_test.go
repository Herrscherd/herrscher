package manager

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func asPrincipal(principal string) context.Context {
	return contracts.WithPrincipal(context.Background(), principal)
}

func governedShop(t *testing.T) (*Handler, *state.State) {
	t.Helper()
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api")
	for _, person := range []organisation.Person{{ID: "sam", Identities: []string{"chat:1"}}, {ID: "lea", Identities: []string{"chat:2"}}} {
		if err := st.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProjectMember("shop", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "lea", projects.RoleRead, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	return h, st
}

func TestAReadOnlyMemberCannotLaunchASessionInTheProject(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.sessionCreateRun(asPrincipal("chat:2"), args("name", "alpha", "project", "shop"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not launch a session: got %v", err)
	}
	if _, exists := h.st.FindSession("alpha"); exists {
		t.Fatal("the refused session must not be recorded")
	}
}

func TestAReadOnlyMemberCannotAttachASessionToTheProject(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Project: "shop", ProjectID: mustProjectID(t, st, "shop"), Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionSetProjectRun(asPrincipal("chat:2"), args("name", "alpha", "project", "shop"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not attach a session: got %v", err)
	}
}

func TestAReadOnlyMemberCannotResumeAProjectSession(t *testing.T) {
	h, st := governedShop(t)
	sess := state.Session{Person: authz.LocalPersonID, Name: "alpha", Project: "shop", ProjectID: mustProjectID(t, st, "shop"), Repo: "api", Archived: true}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.resumeSlot(asPrincipal("chat:2"), sess); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not resume a session: got %v", err)
	}
	if _, err := h.resumeSlot(asPrincipal("chat:1"), sess); err != nil {
		t.Fatalf("an admin resumes a session of the project: %v", err)
	}
}

func mustProjectID(t *testing.T, st *state.State, name string) string {
	t.Helper()
	project, ok := st.FindProject(name)
	if !ok {
		t.Fatalf("no project %q", name)
	}
	return project.ID
}

func localCtx() context.Context {
	return asPrincipal(authz.LocalPrincipal)
}
