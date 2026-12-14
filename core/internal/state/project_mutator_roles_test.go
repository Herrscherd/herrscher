package state

import (
	"errors"
	"slices"
	"testing"
)

func TestAWriterCannotChangeTheMembersOrTheVisibilityOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleWrite, "alice", orgNow()))
	before := st.Projects[0]

	refusals := map[string]error{
		"add member":      st.AddProjectMember("herrscher", "carol", ProjectRoleRead, "bob", orgNow()),
		"remove member":   st.RemoveProjectMember("herrscher", "alice", "bob", orgNow()),
		"change role":     st.SetProjectMemberRole("herrscher", "bob", ProjectRoleAdmin, "bob", orgNow()),
		"set visibility":  st.SetProjectVisibility("herrscher", VisibilityOrg, "bob", orgNow()),
		"add repo":        st.AddProjectRepo("herrscher", "banyan", "bob"),
		"remove repo":     st.RemoveProjectRepo("herrscher", "herrscher", "bob"),
		"element setting": elementVisibilityError(st, "bob"),
	}
	for name, err := range refusals {
		if !errors.Is(err, ErrProjectRole) {
			t.Errorf("%s by a writer = %v, want ErrProjectRole", name, err)
		}
	}
	if got := st.Projects[0]; !slices.Equal(got.Repos, before.Repos) || got.Visibility != before.Visibility || len(got.Members) != len(before.Members) {
		t.Fatalf("refused changes altered the project: %+v", got)
	}
}

func TestAGovernedProjectRefusesAChangeWithoutAnActor(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectRepo("herrscher", "banyan", ""); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("repo add without an actor = %v, want ErrProjectNotMember", err)
	}
	if err := st.SetProjectVisibility("herrscher", VisibilityOrg, "", orgNow()); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("visibility without an actor = %v, want ErrProjectNotMember", err)
	}
	if got := st.Projects[0]; slices.Contains(got.Repos, "banyan") || got.Visibility == VisibilityOrg {
		t.Fatalf("refused change reached the project: %+v", got)
	}
}

func TestAnAdminChangesTheRepositoriesOfAGovernedProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectRepo("herrscher", "banyan", "alice"))
	must(t, st.RemoveProjectRepo("herrscher", "herrscher", "alice"))
	if got := st.Projects[0].Repos; !slices.Equal(got, []string{"banyan"}) {
		t.Fatalf("repos = %v, want [banyan]", got)
	}
}

func TestAnOpenProjectKeepsItsRepositoryChangesWithoutAnActor(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(Project{Name: "open", Repos: []string{"open"}}))
	must(t, st.AddProjectRepo("open", "api", ""))
	must(t, st.RemoveProjectRepo("open", "open", ""))
	if got := st.Projects[0].Repos; !slices.Equal(got, []string{"api"}) {
		t.Fatalf("repos = %v, want [api]", got)
	}
}

func elementVisibilityError(st *State, actor string) error {
	_, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "herrscher", VisibilityOrg, actor, orgNow())
	return err
}
