package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func governedProjectWithStrayViewer(t *testing.T) *state.State {
	t.Helper()
	st := authzState(t, nil, map[string]string{"chat:2": "viewer", "chat:3": "viewer"})
	if err := st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "person-chat:2", projects.RoleRead, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "lead", Project: "shop", Repo: "api", Person: "person-chat:2"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "stray", Project: "shop", Repo: "api", Person: "person-chat:3"}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func dispatchMemoryAs(t *testing.T, st *state.State, session string, args []string) error {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg)
	_, err := h.Dispatch(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), args)
	return err
}

func TestAMemberSessionReachesMemorySearchThroughTheDispatch(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/api": {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
	}})
	st := governedProjectWithStrayViewer(t)
	if err := dispatchMemoryAs(t, st, "lead", []string{"memory", "search", "--text", "api"}); err != nil {
		t.Fatalf("a read member's session was refused memory search: %v", err)
	}
}

func TestAStraySessionOutsideTheProjectIsRefusedMemorySearchAndLocate(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: map[string]contracts.Node{
		"projects/shop/api": {Key: "projects/shop/api", Kind: contracts.KindProject, Title: "api"},
	}})
	st := governedProjectWithStrayViewer(t)
	for _, args := range [][]string{
		{"memory", "search", "--text", "api"},
		{"memory", "locate", "--key", "projects/shop/api"},
	} {
		if err := dispatchMemoryAs(t, st, "stray", args); !errors.Is(err, projects.ErrSessionRole) {
			t.Fatalf("%v from a session outside the governed project: err = %v, want projects.ErrSessionRole", args, err)
		}
	}
}
