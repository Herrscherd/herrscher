package state

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func newElementState(t *testing.T) *State {
	t.Helper()
	st := newGovernedProjectState(t)
	if err := st.AddProjectMember("herrscher", "bob", ProjectRoleWrite, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher"}, nil))
	return st
}

func TestAnElementStartsFromTheVisibilityOfItsKind(t *testing.T) {
	st := newElementState(t)
	if got := st.ProjectElementVisibility("herrscher", ElementRepo, "herrscher"); got != VisibilityProject {
		t.Fatalf("repo starts at %q, want project", got)
	}
	if got := st.ProjectElementVisibility("herrscher", ElementSession, "lead"); got != VisibilityPrivate {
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
	if _, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "herrscher", VisibilityPrivate, PersonActor("alice"), orgNow()); err != nil {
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
	token, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPublic, PersonActor("alice"), orgNow())
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("a public element got no token")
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
	if _, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPrivate, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	if st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", token) {
		t.Fatal("a revoked token still opens the element")
	}
}

func TestEachPublicLinkGetsAFreshToken(t *testing.T) {
	st := newElementState(t)
	first, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPublic, PersonActor("alice"), orgNow())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPrivate, PersonActor("alice"), orgNow()); err != nil {
		t.Fatal(err)
	}
	second, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPublic, PersonActor("alice"), orgNow())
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
		if addErr := st.AddPerson(organisation.Person{ID: person, Name: person}); addErr != nil {
			t.Fatal(addErr)
		}
	}
	if addErr := st.AddProject(Project{Name: "herrscher", Repos: []string{"herrscher"}}); addErr != nil {
		t.Fatal(addErr)
	}
	if addErr := st.AddProjectMember("herrscher", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()); addErr != nil {
		t.Fatal(addErr)
	}
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher"}, nil))
	token, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPublic, PersonActor("alice"), orgNow())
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
	if _, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "herrscher", VisibilityOrg, PersonActor("alice"), orgNow()); err != nil {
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
	_, err := st.SetProjectElementVisibility("herrscher", ElementRepo, "stranger", VisibilityProject, PersonActor("alice"), orgNow())
	if !errors.Is(err, ErrRepoNotInProject) {
		t.Fatalf("err = %v, want ErrRepoNotInProject", err)
	}
}

func TestAnUnknownElementKindOrVisibilityIsRefused(t *testing.T) {
	if _, err := ParseElementKind("pipeline"); !errors.Is(err, ErrUnknownElementKind) {
		t.Fatalf("kind err = %v, want ErrUnknownElementKind", err)
	}
	if _, err := ParseVisibility("everyone"); !errors.Is(err, ErrUnknownVisibility) {
		t.Fatalf("visibility err = %v, want ErrUnknownVisibility", err)
	}
	if got, err := ParseVisibility(" Public "); err != nil || got != VisibilityPublic {
		t.Fatalf("ParseVisibility = %q, %v", got, err)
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

func TestAnElementRefIsRefusedWhenItDoesNotBelongToTheProject(t *testing.T) {
	st := newElementState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"shop"}}))
	must(t, st.AddSessionInSlot(Session{Name: "elsewhere", Project: "shop", Repo: "shop"}, nil))
	st.Schedules = append(
		st.Schedules,
		schedule.Schedule{Name: "digest", Task: "t", Project: "herrscher"},
		schedule.Schedule{Name: "stray", Task: "t", Project: "shop"},
		schedule.Schedule{Name: "via-lead", Task: "t", Session: "lead"},
	)
	cases := []struct {
		name    string
		kind    ElementKind
		ref     string
		wantErr bool
	}{
		{name: "memory of the project", kind: ElementMemory, ref: "herrscher"},
		{name: "memory of another project", kind: ElementMemory, ref: "shop", wantErr: true},
		{name: "session of the project", kind: ElementSession, ref: "lead"},
		{name: "unknown session", kind: ElementSession, ref: "ghost", wantErr: true},
		{name: "session of another project", kind: ElementSession, ref: "elsewhere", wantErr: true},
		{name: "schedule of the project", kind: ElementSchedule, ref: "digest"},
		{name: "schedule reaching the project through its session", kind: ElementSchedule, ref: "via-lead"},
		{name: "unknown schedule", kind: ElementSchedule, ref: "ghost", wantErr: true},
		{name: "schedule of another project", kind: ElementSchedule, ref: "stray", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := st.SetProjectElementVisibility("herrscher", tc.kind, tc.ref, VisibilityPublic, PersonActor("alice"), orgNow())
			if tc.wantErr {
				if !errors.Is(err, ErrElementUnknown) {
					t.Fatalf("err = %v, want ErrElementUnknown", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
}
