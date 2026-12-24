package state

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func newGovernedProjectState(t *testing.T) *State {
	t.Helper()
	st := newOrgState(t)
	if err := st.AddProject(Project{Name: "herrscher", Repos: []string{"herrscher"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAnUngovernedProjectStaysOpenToEveryone(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectRole("open", PersonActor("bob"), ProjectRoleAdmin); err != nil {
		t.Fatalf("ungoverned project refused bob: %v", err)
	}
	if !st.ProjectVisibleTo("open", "bob") {
		t.Fatal("ungoverned project hidden from bob")
	}
}

func TestOnlyTheLocalPersonManagesAnOpenProject(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectAdmin("open", PersonActor(LocalPersonID)); err != nil {
		t.Fatalf("local person refused on an open project: %v", err)
	}
	if err := st.RequireProjectAdmin("open", PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("bob manages an open project: err = %v, want ErrProjectRole", err)
	}
}

func TestTheFirstMemberOfAProjectBecomesItsAdmin(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RequireProjectAdmin("herrscher", PersonActor("alice")); err != nil {
		t.Fatalf("first member is not admin: %v", err)
	}
}

func TestAReadOnlyMemberCannotWrite(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	err := st.RequireProjectRole("herrscher", PersonActor("bob"), ProjectRoleWrite)
	if !errors.Is(err, ErrProjectRole) {
		t.Fatalf("read-only write check = %v, want ErrProjectRole", err)
	}
}

func TestAStrangerIsNotAMember(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RequireProjectRole("herrscher", PersonActor("carol"), ProjectRoleRead); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("stranger check = %v, want ErrProjectNotMember", err)
	}
	if st.ProjectVisibleTo("herrscher", "carol") {
		t.Fatal("private-by-default members visible to a stranger")
	}
}

func TestTheLastOwnerCannotLeaveOrBeDemoted(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.RemoveProjectMember("herrscher", "alice", PersonActor("alice"), orgNow()); !errors.Is(err, ErrProjectLastOwner) {
		t.Fatalf("removing the last owner = %v, want ErrProjectLastOwner", err)
	}
	if err := st.SetProjectMemberRole("herrscher", "alice", ProjectRoleWrite, PersonActor("alice"), orgNow()); !errors.Is(err, ErrProjectLastOwner) {
		t.Fatalf("demoting the last owner = %v, want ErrProjectLastOwner", err)
	}
	if err := st.RequireProjectAdmin("herrscher", PersonActor("alice")); err != nil {
		t.Fatalf("the last owner lost its role after a refused change: %v", err)
	}
}

func TestAnOrgMemberInheritsTheOrgRole(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.CreateOrg("vsk", "carol"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", organisation.Owner("vsk"), ProjectRoleWrite, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RequireProjectRole("herrscher", PersonActor("carol"), ProjectRoleWrite); err != nil {
		t.Fatalf("org member does not inherit the org's project role: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("herrscher", PersonActor("carol")), ErrProjectRole) {
		t.Fatal("org role of write granted admin")
	}
}

func TestAnUnknownMemberIsRefused(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "ghost", ProjectRoleRead, PersonActor("alice"), orgNow()); !errors.Is(err, ErrProjectMemberUnknown) {
		t.Fatalf("unknown member = %v, want ErrProjectMemberUnknown", err)
	}
}

func TestAFailedChangeLeavesTheProjectUntouched(t *testing.T) {
	st := newGovernedProjectState(t)
	before := len(st.Projects[0].Members)
	if err := st.AddProjectMember("herrscher", "alice", ProjectRoleRead, PersonActor("alice"), orgNow()); !errors.Is(err, ErrProjectMemberListed) {
		t.Fatalf("duplicate member = %v, want ErrProjectMemberListed", err)
	}
	if got := len(st.Projects[0].Members); got != before {
		t.Fatalf("members = %d after a refused add, want %d", got, before)
	}
}

func TestAProjectRunsOnlyOnItsDeclaredHosts(t *testing.T) {
	st := newGovernedProjectState(t)
	for _, name := range []string{"h1", "h2"} {
		if err := st.AddHost(Host{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProjectHost("herrscher", "h1", PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if host, err := st.ProjectHostFor("herrscher", ""); err != nil || host != "h1" {
		t.Fatalf("default host = (%q, %v), want h1", host, err)
	}
	if _, err := st.ProjectHostFor("herrscher", "h2"); !errors.Is(err, ErrProjectHostUnknown) {
		t.Fatalf("undeclared host = %v, want ErrProjectHostUnknown", err)
	}
}

func TestAProjectWithoutDeclaredHostsAcceptsAnyHost(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(Project{Name: "free", Repos: []string{"free"}}); err != nil {
		t.Fatal(err)
	}
	if host, err := st.ProjectHostFor("free", "h9"); err != nil || host != "h9" {
		t.Fatalf("host = (%q, %v), want h9 unchanged", host, err)
	}
}

func TestAPrivateProjectHidesItsMembersFromThem(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectVisibility("herrscher", VisibilityPrivate, PersonActor("alice"), orgNow()); err != nil {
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
	if err := st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMemberRole("herrscher", "bob", ProjectRoleWrite, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	journal := st.Projects[0].Journal
	last := journal[len(journal)-1]
	if last.Action != ProjectActionMemberRole || last.Subject != "bob" || last.Role != ProjectRoleWrite || last.By != "alice" {
		t.Fatalf("last journal entry = %+v, want a role change of bob by alice", last)
	}
}

func TestAnOrgLeavingTakesItsConnectionsOffTheProject(t *testing.T) {
	st := newGovernedProjectState(t)
	if err := st.CreateOrg("vsk", "carol"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("herrscher", organisation.Owner("vsk"), ProjectRoleWrite, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	noComputed := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := st.AddDeclaredConnection("banyan:vsk-bot", "banyan", "alice", false, noComputed); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg("banyan:vsk-bot", "vsk"); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachProjectConnection("herrscher", "banyan:vsk-bot", PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if got := len(st.Projects[0].Connections); got != 0 {
		t.Fatalf("connections after the org left = %d, want 0", got)
	}
}

func TestAnOrgOwnerLeavingKeepsTheProjectRepositoriesAndOtherOwners(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.CreateOrg("vsk", "carol"))
	must(t, st.AddProjectRepo("herrscher", "banyan", PersonActor("alice")))
	must(t, st.AddProjectMember("herrscher", organisation.Owner("vsk"), ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	if _, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "banyan", VisibilityOrg, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	must(t, st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), PersonActor("alice"), orgNow()))

	project, _ := st.FindProject("herrscher")
	if !slices.Equal(project.Repos, []string{"herrscher", "banyan"}) {
		t.Fatalf("repos after the org left = %v, want both kept", project.Repos)
	}
	if got := st.ProjectElementVisibility("herrscher", ElementRepo, "banyan"); got != VisibilityOrg {
		t.Fatalf("repository visibility after the org left = %q, want org", got)
	}
	if err := st.RequireProjectAdmin("herrscher", PersonActor("alice")); err != nil {
		t.Fatalf("the other owner lost the project: %v", err)
	}
	if err := st.RequireProjectRole("herrscher", PersonActor("carol"), ProjectRoleRead); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("carol kept a right through the org that left: %v", err)
	}
}

func TestAnOrgLeavingKeepsTheProjectsMemoryAndSessions(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.CreateOrg("vsk", "carol"))
	must(t, st.AddProjectMember("herrscher", organisation.Owner("vsk"), ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	if _, err := st.SetProjectElementVisibility("herrscher", ElementMemory, "herrscher", VisibilityOrg, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", Person: "alice"}, nil))
	must(t, st.SetProjectPinned("lead", "herrscher"))
	project, _ := st.FindProject("herrscher")
	before, _ := st.FindSession("lead")

	must(t, st.RemoveProjectMember("herrscher", organisation.Owner("vsk"), PersonActor("alice"), orgNow()))

	if kept, ok := st.FindProject("herrscher"); !ok || kept.ID != project.ID {
		t.Fatalf("the project did not survive its org leaving: %+v", kept)
	}
	if got := st.ProjectElementVisibility("herrscher", ElementMemory, "herrscher"); got != VisibilityOrg {
		t.Fatalf("the memory element changed to %q after the org left", got)
	}
	after, _ := st.FindSession("lead")
	if after.MemoryProject != before.MemoryProject || after.MemoryProjectID != project.ID || after.ProjectID != project.ID || !after.ProjectPinned {
		t.Fatalf("the session's memory root changed: before %+v, after %+v", before, after)
	}
}
