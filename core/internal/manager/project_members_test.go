package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

func TestAnOpenProjectIsManagedOnlyByTheLocalPerson(t *testing.T) {
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api")
	if err := st.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	_, err := h.projectAddRun(asPrincipal("chat:1"), args("project", "shop", "member", "sam", "role", "admin"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a linked person must not take over an open project: got %v", err)
	}
	if _, err := h.projectAddRun(localCtx(), args("project", "shop", "member", "sam", "role", "admin")); err != nil {
		t.Fatalf("the local person manages the open project: %v", err)
	}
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

func TestAReadOnlyMemberCannotManageTheProject(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.projectRoleRun(asPrincipal("chat:2"), args("project", "shop", "member", "lea", "role", "admin"))
	if !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not change roles: got %v", err)
	}
}

func TestAnAdminManagesTheMembersOfTheProject(t *testing.T) {
	h, st := governedShop(t)
	if _, err := h.projectRoleRun(asPrincipal("chat:1"), args("project", "shop", "member", "lea", "role", "write")); err != nil {
		t.Fatalf("the admin promotes lea: %v", err)
	}
	if err := st.RequireProjectRole("shop", authz.PersonActor("lea"), projects.RoleWrite); err != nil {
		t.Fatalf("lea does not write: %v", err)
	}
	if !errors.Is(st.RequireProjectAdmin("shop", authz.PersonActor("lea")), projects.ErrRole) {
		t.Fatal("lea holds more than write")
	}
	if _, err := h.projectRemoveRun(asPrincipal("chat:1"), args("project", "shop", "member", "lea")); err != nil {
		t.Fatalf("the admin removes lea: %v", err)
	}
	if err := st.RequireProjectRole("shop", authz.PersonActor("lea"), projects.RoleRead); !errors.Is(err, projects.ErrNotMember) {
		t.Fatal("lea must have left the project")
	}
}

func TestTheLastOwnerCannotBeRemoved(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.projectRemoveRun(asPrincipal("chat:1"), args("project", "shop", "member", "sam"))
	if !errors.Is(err, projects.ErrLastOwner) {
		t.Fatalf("the last owner must stay: got %v", err)
	}
}

func TestAnUnknownMemberIsRefused(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.projectAddRun(asPrincipal("chat:1"), args("project", "shop", "member", "ghost", "role", "read"))
	if !errors.Is(err, projects.ErrMemberUnknown) {
		t.Fatalf("an identifier nobody holds must be refused: got %v", err)
	}
}

func TestAnUnknownHostIsRefused(t *testing.T) {
	h, _ := governedShop(t)
	_, err := h.projectHostAddRun(asPrincipal("chat:1"), args("project", "shop", "host", "nowhere"))
	if !errors.Is(err, state.ErrUnknownHost) {
		t.Fatalf("a host nobody registered must be refused: got %v", err)
	}
}

func TestAPrivateProjectIsHiddenFromItsReadOnlyMembers(t *testing.T) {
	h, _ := governedShop(t)
	if _, err := h.projectVisibilityRun(asPrincipal("chat:1"), args("project", "shop", "visibility", "private")); err != nil {
		t.Fatalf("the admin sets the visibility: %v", err)
	}
	if names := projectNames(h.visibleProjects(asPrincipal("chat:2"))); slices.Contains(names, "shop") {
		t.Fatalf("lea lists %v, the private project must not appear", names)
	}
	if names := projectNames(h.visibleProjects(asPrincipal("chat:1"))); !slices.Contains(names, "shop") {
		t.Fatalf("the admin lists %v, the project must appear", names)
	}
	_, err := h.projectShowRun(asPrincipal("chat:2"), args("name", "shop"))
	if _, isNotFound := errors.AsType[*projects.NotFoundError](err); !isNotFound {
		t.Fatalf("lea shows the private project: got %v", err)
	}
}

func projectNames(projects []projects.Project) []string {
	names := make([]string, 0, len(projects))
	for idx := range projects {
		names = append(names, projects[idx].Name)
	}
	return names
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

func TestTheLocalPersonAddsARepositoryToAnOpenProject(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _, st := projectFixture(t, workspace)
	addProjectFixture(t, st, "shop", "api")
	if _, err := h.projectRepoAddRun(localCtx(), args("project", "shop", "repo", "web")); err != nil {
		t.Fatalf("the local person manages an open project: %v", err)
	}
	if !slices.Contains(mustProject(t, st, "shop").Repos, "web") {
		t.Fatal("the repository must be added to the open project")
	}
}

func TestAReadOnlyMemberCannotAddARepositoryToAGovernedProject(t *testing.T) {
	h, _ := governedShop(t)
	if _, err := h.projectRepoAddRun(asPrincipal("chat:2"), args("project", "shop", "repo", "web")); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a read-only member must not add a repository: got %v", err)
	}
}

func mustProject(t *testing.T, st *state.State, name string) projects.Project {
	t.Helper()
	project, ok := st.FindProject(name)
	if !ok {
		t.Fatalf("no project %q", name)
	}
	return project
}

func localCtx() context.Context {
	return asPrincipal(authz.LocalPrincipal)
}

func TestAgentListsOnlyTheProjectsItsPersonSees(t *testing.T) {
	h, st := governedShop(t)
	if err := st.AddProject(projects.Project{Name: "vault", Visibility: projects.VisibilityPrivate}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("vault", "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: "lea", Name: "alpha", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := h.projectListRun(asPrincipal(authz.SessionPrincipal("alpha").ID), jsonArgs())
	if err != nil {
		t.Fatal(err)
	}
	if got := jsonBody(t, res); got != `[{"name":"shop","abbrev":"SP","repos":["api"]}]` {
		t.Fatalf("an agent of lea listed %s, want only shop, which lea is a member of", got)
	}
}
