package manager

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func governedShopWithRepos(t *testing.T) (*Handler, *state.State) {
	t.Helper()
	h, _, st := projectFixture(t, t.TempDir())
	addProjectFixture(t, st, "shop", "api", "web")
	for _, person := range []state.Person{{ID: "sam", Identities: []string{"chat:1"}}, {ID: "lea", Identities: []string{"chat:2"}}} {
		if err := st.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProjectMember("shop", "sam", state.ProjectRoleAdmin, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember("shop", "lea", state.ProjectRoleRead, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	return h, st
}

func TestAPrivateRepositoryIsHiddenFromAReadOnlyMember(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	if _, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "repo", "ref", "web", "visibility", "private")); err != nil {
		t.Fatalf("the admin hides web: %v", err)
	}
	res, err := h.projectShowRun(asPrincipal("chat:2"), args("name", "shop"))
	if err != nil {
		t.Fatal(err)
	}
	row, ok := res.Data().(string)
	if !ok || strings.Contains(row, "web") || !strings.Contains(row, "api") {
		t.Fatalf("read-only member sees %q, want api only", row)
	}
	admin, err := h.projectShowRun(asPrincipal("chat:1"), args("name", "shop"))
	if err != nil {
		t.Fatal(err)
	}
	if got, isText := admin.Data().(string); !isText || !strings.Contains(got, "web") {
		t.Fatalf("admin sees %q, want web too", got)
	}
}

func TestOnlyTheAdminChangesAnElementVisibility(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	_, err := h.projectElementRun(asPrincipal("chat:2"), args("project", "shop", "kind", "repo", "ref", "api", "visibility", "private"))
	if !errors.Is(err, state.ErrProjectRole) {
		t.Fatalf("a read-only member changed an element: got %v", err)
	}
}

func TestAPublicLinkReplyCarriesTheToken(t *testing.T) {
	h, st := governedShopWithRepos(t)
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "lead", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "session", "ref", "lead", "visibility", "public"))
	if err != nil {
		t.Fatal(err)
	}
	text, isText := res.Data().(string)
	if !isText || !strings.Contains(text, "lnk_") {
		t.Fatalf("reply %q carries no link token", text)
	}
	if st.ProjectElementVisibility("shop", state.ElementSession, "lead") != state.VisibilityPublic {
		t.Fatal("the public visibility was not recorded")
	}
}

func TestAnElementOfAnUnknownRepositoryIsRefused(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	_, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "repo", "ref", "ghost", "visibility", "project"))
	if err == nil {
		t.Fatal("a repository the project does not hold was accepted")
	}
}

func TestAnElementRefThatTheProjectDoesNotHoldIsRefused(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	_, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "session", "ref", "ghost", "visibility", "public"))
	if !errors.Is(err, state.ErrElementUnknown) {
		t.Fatalf("err = %v, want ErrElementUnknown", err)
	}
}

func TestAnUnknownElementKindOrVisibilityIsRefused(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	if _, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "pipeline", "ref", "api", "visibility", "project")); err == nil {
		t.Fatal("an unknown element kind was accepted")
	}
	if _, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "repo", "ref", "api", "visibility", "everyone")); err == nil {
		t.Fatal("an unknown visibility was accepted")
	}
}

func TestAPrivateRepositoryIsHiddenFromAReadOnlyMemberInJSONToo(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	if _, err := h.projectElementRun(asPrincipal("chat:1"), args("project", "shop", "kind", "repo", "ref", "web", "visibility", "private")); err != nil {
		t.Fatalf("the admin hides web: %v", err)
	}
	in := args("name", "shop")
	in.JSON = true
	res, err := h.projectShowRun(asPrincipal("chat:2"), in)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := res.Data().(string)
	if !ok || strings.Contains(body, "web") || !strings.Contains(body, "api") {
		t.Fatalf("read-only member's JSON shows %q, want api only", body)
	}
}

func TestAPublicElementJSONCarriesTheLinkToken(t *testing.T) {
	h, _ := governedShopWithRepos(t)
	res, err := h.projectElementRun(asPrincipal("chat:1"), jsonArgs("project", "shop", "kind", "repo", "ref", "api", "visibility", "public"))
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Kind       string `json:"kind"`
		Ref        string `json:"ref"`
		Visibility string `json:"visibility"`
		Token      string `json:"token"`
	}
	if err := json.Unmarshal([]byte(jsonBody(t, res)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != "repo" || view.Ref != "api" || view.Visibility != "public" || !strings.HasPrefix(view.Token, "lnk_") {
		t.Fatalf("the element JSON is %+v, want the element and its link token", view)
	}
}
