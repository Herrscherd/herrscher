package sessioncmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

func asPrincipal(principal string) context.Context {
	return contracts.WithPrincipal(context.Background(), principal)
}

func governedShop(t *testing.T) (*stage, *state.State) {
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
	_, err := h.needs().create(asPrincipal("chat:2"), args("name", "alpha", "project", "shop"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not launch a session: got %v", err)
	}
	if _, exists := h.st.FindSession("alpha"); exists {
		t.Fatal("the refused session must not be recorded")
	}
}

func TestAReadOnlyMemberIsRefusedBeforeTheNameIsLookedUp(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.needs().create(asPrincipal("chat:2"), args("name", "alpha", "project", "shop", "under", "somewhere"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("err = %v, want the refusal of the role and nothing of the session that exists", err)
	}
}

func TestAReadOnlyMemberLearnsNothingOfTheHostOfTheProject(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddHost(fleet.Host{Name: "build1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectHost("shop", "build1", authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	h.hs.remoteHosts = &fakeHosts{name: "build1"}
	world := launchWorld(h)
	world.CheckAccount = func(context.Context, launchtest.Account) error {
		return errors.New("the host does not have the account")
	}
	asked := args("name", "alpha", "project", "shop", "vendor", "banyan", "account", "perso")
	_, createErr := h.needs().create(asPrincipal("chat:2"), asked)
	for _, err := range []error{h.needs().CheckPayment(asPrincipal("chat:2"), asked), createErr} {
		if !errors.Is(err, projects.ErrRole) {
			t.Fatalf("err = %v, want the refusal of the role", err)
		}
		if strings.Contains(err.Error(), "build1") {
			t.Fatalf("the refusal %q names the host of the project", err)
		}
	}
	if len(world.Accounts) != 0 {
		t.Fatalf("the host was asked for an account: %v", world.Accounts)
	}
}

func TestAReadOnlyMemberCannotAttachASessionToTheProject(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Project: "shop", ProjectID: mustProjectID(t, st, "shop"), Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.needs().setProject(asPrincipal("chat:2"), args("name", "alpha", "project", "shop"))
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
	if _, err := h.needs().resume(asPrincipal("chat:2"), args("name", "alpha")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not resume a session: got %v", err)
	}
	if _, err := h.needs().resume(asPrincipal("chat:1"), args("name", "alpha")); err != nil {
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
