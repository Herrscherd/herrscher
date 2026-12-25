package state

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func newGovernedProjectState(t *testing.T) *State {
	t.Helper()
	st := newOrgState(t)
	if err := st.AddProject(projects.Project{Name: "herrscher", Repos: []string{"herrscher"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", "alice", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAnUngovernedProjectStaysOpenToEveryone(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectRole("open", authz.PersonActor("bob"), projects.RoleAdmin); err != nil {
		t.Fatalf("ungoverned project refused bob: %v", err)
	}
	if !st.ProjectVisibleTo("open", "bob") {
		t.Fatal("ungoverned project hidden from bob")
	}
}

func TestOnlyTheLocalPersonManagesAnOpenProject(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectAdmin("open", authz.PersonActor(authz.LocalPersonID)); err != nil {
		t.Fatalf("local person refused on an open project: %v", err)
	}
	if err := st.RequireProjectAdmin("open", authz.PersonActor("bob")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("bob manages an open project: err = %v, want ErrRole", err)
	}
}

func TestTheFirstMemberOfAProjectBecomesItsAdmin(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RequireProjectAdmin("herrscher", authz.PersonActor("alice")); err != nil {
		t.Fatalf("first member is not admin: %v", err)
	}
}

func TestAReadOnlyMemberCannotWrite(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	err := st.RequireProjectRole("herrscher", authz.PersonActor("bob"), projects.RoleWrite)
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("read-only write check = %v, want ErrRole", err)
	}
}

func TestAStrangerIsNotAMember(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RequireProjectRole("herrscher", authz.PersonActor("carol"), projects.RoleRead); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("stranger check = %v, want ErrNotMember", err)
	}
	if st.ProjectVisibleTo("herrscher", "carol") {
		t.Fatal("private-by-default members visible to a stranger")
	}
}

func TestTheLastOwnerCannotLeaveOrBeDemoted(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RemoveProjectMember("herrscher", "alice", authz.PersonActor("alice"), orgNow()); !errors.Is(err, projects.ErrLastOwner) {
		t.Fatalf("removing the last owner = %v, want ErrLastOwner", err)
	}
	if err := st.SetProjectMemberRole("herrscher", "alice", projects.RoleWrite, authz.PersonActor("alice"), orgNow()); !errors.Is(err, projects.ErrLastOwner) {
		t.Fatalf("demoting the last owner = %v, want ErrLastOwner", err)
	}
	if err := st.RequireProjectAdmin("herrscher", authz.PersonActor("alice")); err != nil {
		t.Fatalf("the last owner lost its role after a refused change: %v", err)
	}
}

func TestAnOrgMemberInheritsTheOrgRole(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.CreateOrg("vsk", "carol"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", organisation.Owner("vsk"), projects.RoleWrite, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectRole("herrscher", authz.PersonActor("carol"), projects.RoleWrite); err != nil {
		t.Fatalf("org member does not inherit the org's project role: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("herrscher", authz.PersonActor("carol")), projects.ErrRole) {
		t.Fatal("org role of write granted admin")
	}
}

func TestAnUnknownMemberIsRefused(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "ghost", projects.RoleRead, authz.PersonActor("alice"), orgNow()); !errors.Is(err, projects.ErrMemberUnknown) {
		t.Fatalf("unknown member = %v, want ErrMemberUnknown", err)
	}
}

func TestAFailedChangeLeavesTheProjectUntouched(t *testing.T) {
	st := newGovernedProjectState(t)
	before := len(st.Projects[0].Members)
	if err := st.AddProjectMember("herrscher", "alice", projects.RoleRead, authz.PersonActor("alice"), orgNow()); !errors.Is(err, projects.ErrMemberListed) {
		t.Fatalf("duplicate member = %v, want ErrMemberListed", err)
	}
	if got := len(st.Projects[0].Members); got != before {
		t.Fatalf("members = %d after a refused add, want %d", got, before)
	}
}

func TestAProjectRunsOnlyOnItsDeclaredHosts(t *testing.T) {
	st := newGovernedProjectState(t)
	for _, name := range []string{"h1", "h2"} {
		if err := st.AddHost(fleet.Host{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProjectHost("herrscher", "h1", authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if host, err := st.ProjectHostFor("herrscher", ""); err != nil || host != "h1" {
		t.Fatalf("default host = (%q, %v), want h1", host, err)
	}
	if _, err := st.ProjectHostFor("herrscher", "h2"); !errors.Is(err, projects.ErrHostUnknown) {
		t.Fatalf("undeclared host = %v, want ErrHostUnknown", err)
	}
}

func TestAProjectWithoutDeclaredHostsAcceptsAnyHost(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(projects.Project{Name: "free", Repos: []string{"free"}}); err != nil {
		t.Fatal(err)
	}
	if host, err := st.ProjectHostFor("free", "h9"); err != nil || host != "h9" {
		t.Fatalf("host = (%q, %v), want h9 unchanged", host, err)
	}
}

func TestAPrivateProjectHidesItsMembersFromThem(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectVisibility("herrscher", projects.VisibilityPrivate, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.ProjectVisibleTo("herrscher", "bob") {
		t.Fatal("private project visible to a read-only member")
	}
	if !st.ProjectVisibleTo("herrscher", "alice") {
		t.Fatal("private project hidden from its admin")
	}
}

func TestTheJournalNamesTheAuthorOfEachChange(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMemberRole("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	journal := st.Projects[0].Journal
	last := journal[len(journal)-1]
	if last.Action != projects.ActionMemberRole || last.Subject != "bob" || last.Role != projects.RoleWrite || last.By != "alice" {
		t.Fatalf("last journal entry = %+v, want a role change of bob by alice", last)
	}
}

func TestAnOrgLeavingTakesItsConnectionsOffTheProject(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.CreateOrg("vsk", "carol"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", organisation.Owner("vsk"), projects.RoleWrite, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	noComputed := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := st.AddDeclaredConnection("banyan:vsk-bot", "banyan", "alice", false, noComputed); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("banyan:vsk-bot", "vsk"); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachProjectConnection("herrscher", "banyan:vsk-bot", authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if got := len(st.Projects[0].Connections); got != 0 {
		t.Fatalf("connections after the org left = %d, want 0", got)
	}
}

func TestAnOrgOwnerLeavingKeepsTheProjectRepositoriesAndOtherOwners(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.CreateOrg("vsk", "carol"))
	must(t, st.AddProjectRepo("herrscher", "banyan", authz.PersonActor("alice")))
	must(t, st.AddProjectMember("herrscher", organisation.Owner("vsk"), projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	if _, err := st.SetProjectElementVisibility("herrscher", projects.ElementRepo, "banyan", projects.VisibilityOrg, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	must(t, st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), authz.PersonActor("alice"), orgNow()))

	project, _ := st.FindProject("herrscher")
	if !slices.Equal(project.Repos, []string{"herrscher", "banyan"}) {
		t.Fatalf("repos after the org left = %v, want both kept", project.Repos)
	}
	if got := st.ProjectElementVisibility("herrscher", projects.ElementRepo, "banyan"); got != projects.VisibilityOrg {
		t.Fatalf("repository visibility after the org left = %q, want org", got)
	}
	if err := st.RequireProjectAdmin("herrscher", authz.PersonActor("alice")); err != nil {
		t.Fatalf("the other owner lost the project: %v", err)
	}
	if err := st.RequireProjectRole("herrscher", authz.PersonActor("carol"), projects.RoleRead); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("carol kept a right through the org that left: %v", err)
	}
}

func TestAnOrgLeavingKeepsTheProjectsMemoryAndSessions(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.CreateOrg("vsk", "carol"))
	must(t, st.AddProjectMember("herrscher", organisation.Owner("vsk"), projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	if _, err := st.SetProjectElementVisibility("herrscher", projects.ElementMemory, "herrscher", projects.VisibilityOrg, authz.PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", Person: "alice"}, nil))
	must(t, st.SetProjectPinned("lead", "herrscher"))
	project, _ := st.FindProject("herrscher")
	before, _ := st.FindSession("lead")

	must(t, st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), authz.PersonActor("alice"), orgNow()))

	if kept, ok := st.FindProject("herrscher"); !ok || kept.ID != project.ID {
		t.Fatalf("the project did not survive its org leaving: %+v", kept)
	}
	if got := st.ProjectElementVisibility("herrscher", projects.ElementMemory, "herrscher"); got != projects.VisibilityOrg {
		t.Fatalf("the memory element changed to %q after the org left", got)
	}
	after, _ := st.FindSession("lead")
	if after.MemoryProject != before.MemoryProject || after.MemoryProjectID != project.ID || after.ProjectID != project.ID || !after.ProjectPinned {
		t.Fatalf("the session's memory root changed: before %+v, after %+v", before, after)
	}
}
