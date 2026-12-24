package manager

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnUnlinkedHumanCannotChangeAnOpenProject(t *testing.T) {
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api")
	if err := st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	_, err := h.projectAddRun(asPrincipal("chat:9"), args("project", "shop", "member", "sam", "role", "read"))
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("an unlinked human must not act as the local owner of an open project: got %v", err)
	}
	if project, _ := st.FindProject("shop"); len(project.Members) != 0 {
		t.Fatalf("the refused add must leave no member behind: %v", project.Members)
	}
}

func TestAnUnlinkedHumanCannotJoinAProject(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddPerson(organisation.Person{ID: state.LocalPersonID, Identities: []string{state.LocalPersonID}}); err != nil && !errors.Is(err, organisation.ErrPersonExists) {
		t.Fatal(err)
	}
	const token = "invitation-token"
	if err := st.IssueProjectInvite("shop", state.ProjectRoleRead, state.PersonActor("sam"), organisation.InviteDigest(token), time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := h.projectJoinRun(asPrincipal("chat:9"), contracts.Input{Rest: []string{token}})
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("an unlinked human must not join through an invitation: got %v", err)
	}
	if err := st.RequireProjectRole("shop", state.PersonActor(state.LocalPersonID), state.ProjectRoleRead); !errors.Is(err, state.ErrProjectNotMember) {
		t.Fatal("the local person must not be recorded as a member of the project")
	}
}

func TestAnEmptyPrincipalCannotChangeAnOpenProject(t *testing.T) {
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api")
	_, err := h.projectAddRun(asPrincipal(""), args("project", "shop", "member", "sam", "role", "read"))
	if !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("a caller without identity acted as the local owner: got %v", err)
	}
}
