package state

import (
	"errors"
	"path/filepath"
	"testing"
)

func newElementState(t *testing.T) *State {
	t.Helper()
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", ProjectRoleWrite, "alice", orgNow()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAnElementStartsFromTheVisibilityOfItsKind(t *testing.T) {
	st := newElementState(t)
	if got := st.ProjectElementVisibility("herrscher", ElementRepo, "herrscher"); got != ElementProject {
		t.Fatalf("repo starts at %q, want project", got)
	}
	if got := st.ProjectElementVisibility("herrscher", ElementSession, "lead"); got != ElementPrivate {
		t.Fatalf("session starts at %q, want private", got)
	}
}

func TestAnElementOfAGovernedProjectIsHiddenFromStrangersAndFromWhatItsKindHides(t *testing.T) {
	st := newElementState(t)
	if st.ElementVisibleTo("herrscher", ElementSession, "lead", "bob", "") {
		t.Fatal("a private session shown to a writing member")
	}
	if !st.ElementVisibleTo("herrscher", ElementSession, "lead", "alice", "") {
		t.Fatal("a private session hidden from the admin")
	}
	if st.ElementVisibleTo("herrscher", ElementRepo, "herrscher", "carol", "") {
		t.Fatal("a repository of the project shown to a stranger")
	}
	if !st.ElementVisibleTo("herrscher", ElementRepo, "herrscher", "bob", "") {
		t.Fatal("a project-shared repository hidden from a member")
	}
}

func TestAPrivateElementIsShownToTheAdminsOnly(t *testing.T) {
	st := newElementState(t)
	if _, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "herrscher", ElementPrivate, "alice", orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.ElementVisibleTo("herrscher", ElementRepo, "herrscher", "bob", "") {
		t.Fatal("a private repository shown to a writing member")
	}
	if !st.ElementVisibleTo("herrscher", ElementRepo, "herrscher", "alice", "") {
		t.Fatal("a private repository hidden from its admin")
	}
}

func TestAPublicLinkElementIsShownToItsTokenAndRevokedWhenMovedAway(t *testing.T) {
	st := newElementState(t)
	token, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPublicLink, "alice", orgNow())
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("a public-link element got no token")
	}
	if !st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", token) {
		t.Fatal("the token holder is refused")
	}
	if st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", "lnk_wrong") {
		t.Fatal("a wrong token opens the element")
	}
	if st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", "") {
		t.Fatal("a stranger without token sees the element")
	}
	if _, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPrivate, "alice", orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", token) {
		t.Fatal("a revoked token still opens the element")
	}
}

func TestEachPublicLinkGetsAFreshToken(t *testing.T) {
	st := newElementState(t)
	first, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPublicLink, "alice", orgNow())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPrivate, "alice", orgNow()); err != nil {
		t.Fatal(err)
	}
	second, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPublicLink, "alice", orgNow())
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("a re-shared element reuses its revoked token")
	}
}

func TestAPublicLinkTokenSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alice", "carol"} {
		if addErr := st.AddPerson(Person{ID: person, Name: person}); addErr != nil {
			t.Fatal(addErr)
		}
	}
	if addErr := st.AddProject(Project{Name: "herrscher", Repos: []string{"herrscher"}}); addErr != nil {
		t.Fatal(addErr)
	}
	if addErr := st.AddProjectMember("herrscher", "alice", ProjectRoleAdmin, "alice", orgNow()); addErr != nil {
		t.Fatal(addErr)
	}
	token, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", ElementPublicLink, "alice", orgNow())
	if err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !back.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", token) {
		t.Fatal("the link token did not survive a reload")
	}
}

func TestAnElementChangeIsJournaledWithItsAuthor(t *testing.T) {
	st := newElementState(t)
	if _, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "herrscher", ElementOrg, "alice", orgNow()); err != nil {
		t.Fatal(err)
	}
	journal := st.Projects[0].Journal
	last := journal[len(journal)-1]
	if last.Action != ProjectActionElement || last.By != "alice" || last.Subject != "repo:herrscher=org" {
		t.Fatalf("last journal entry = %+v", last)
	}
}

func TestAnElementOfAProjectRepoIsRefusedWhenNotARepo(t *testing.T) {
	st := newElementState(t)
	_, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "stranger", ElementProject, "alice", orgNow())
	if !errors.Is(err, ErrRepoNotInProject) {
		t.Fatalf("err = %v, want ErrRepoNotInProject", err)
	}
}

func TestAnUnknownElementKindOrVisibilityIsRefused(t *testing.T) {
	if _, err := ParseElementKind("pipeline"); !errors.Is(err, ErrUnknownElementKind) {
		t.Fatalf("kind err = %v, want ErrUnknownElementKind", err)
	}
	if _, err := ParseElementVisibility("everyone"); !errors.Is(err, ErrUnknownElementVisibility) {
		t.Fatalf("visibility err = %v, want ErrUnknownElementVisibility", err)
	}
	if got, err := ParseElementVisibility(" Public-Link "); err != nil || got != ElementPublicLink {
		t.Fatalf("ParseElementVisibility = %q, %v", got, err)
	}
}

func TestAPersonalProjectKeepsItsElementsForTheLocalPerson(t *testing.T) {
	st := newOrgState(t)
	if err := st.AddProject(Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if !st.ElementVisibleTo("open", ElementRepo, "open", "bob", "") {
		t.Fatal("a personal project repository hidden from a second person")
	}
	if st.ElementVisibleTo("open", ElementSession, "lead", "bob", "") {
		t.Fatal("a private session of a personal project shown to a second person")
	}
	if !st.ElementVisibleTo("open", ElementSession, "lead", LocalPersonID, "") {
		t.Fatal("a session of a personal project hidden from the local person")
	}
}
