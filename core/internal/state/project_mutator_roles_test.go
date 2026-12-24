package state

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAWriterCannotChangeTheMembersOrTheVisibilityOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	before := st.Projects[0]

	refusals := map[string]error{
		"add member":      st.AddProjectMember("herrscher", "carol", projects.RoleRead, authz.PersonActor("bob"), orgNow()),
		"remove member":   st.RemoveProjectMember("herrscher", "alice", authz.PersonActor("bob"), orgNow()),
		"change role":     st.SetProjectMemberRole("herrscher", "bob", projects.RoleAdmin, authz.PersonActor("bob"), orgNow()),
		"set visibility":  st.SetProjectVisibility("herrscher", projects.VisibilityOrg, authz.PersonActor("bob"), orgNow()),
		"add repo":        st.AddProjectRepo("herrscher", "banyan", authz.PersonActor("bob")),
		"remove repo":     st.RemoveProjectRepo("herrscher", "herrscher", authz.PersonActor("bob")),
		"element setting": elementVisibilityError(st, "bob"),
	}
	for name, err := range refusals {
		if !errors.Is(err, projects.ErrRole) {
			t.Errorf("%s by a writer = %v, want ErrRole", name, err)
		}
	}
	if got := st.Projects[0]; !slices.Equal(got.Repos, before.Repos) || got.Visibility != before.Visibility || len(got.Members) != len(before.Members) {
		t.Fatalf("refused changes altered the project: %+v", got)
	}
}

func TestAGovernedProjectRefusesAChangeWithoutAnActor(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectRepo("herrscher", "banyan", authz.PersonActor("")); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("repo add without an actor = %v, want ErrCallerUnlinked", err)
	}
	if err := st.SetProjectVisibility("herrscher", projects.VisibilityOrg, authz.PersonActor(""), orgNow()); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("visibility without an actor = %v, want ErrCallerUnlinked", err)
	}
	if got := st.Projects[0]; slices.Contains(got.Repos, "banyan") || got.Visibility == projects.VisibilityOrg {
		t.Fatalf("refused change reached the project: %+v", got)
	}
}

func TestAnAdminChangesTheRepositoriesOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectRepo("herrscher", "banyan", authz.PersonActor("alice")))
	must(t, st.RemoveProjectRepo("herrscher", "herrscher", authz.PersonActor("alice")))
	if got := st.Projects[0].Repos; !slices.Equal(got, []string{"banyan"}) {
		t.Fatalf("repos = %v, want [banyan]", got)
	}
}

func TestAnOpenProjectKeepsItsRepositoryChangesWithoutAnActor(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}))
	must(t, st.AddProjectRepo("open", "api", authz.PersonActor("")))
	must(t, st.RemoveProjectRepo("open", "open", authz.PersonActor("")))
	if got := st.Projects[0].Repos; !slices.Equal(got, []string{"api"}) {
		t.Fatalf("repos = %v, want [api]", got)
	}
}

func elementVisibilityError(st *State, actor string) error {
	_, err := st.SetProjectElementVisibility("herrscher", projects.ElementRepo, "herrscher", projects.VisibilityOrg, authz.PersonActor(actor), orgNow())
	return err
}
