package state

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newIdentityState(t *testing.T) *State {
	t.Helper()
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAProjectGetsAStableIdentifier(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProject(Project{Name: "blog", Repos: []string{"site"}}))
	shop, _ := st.FindProject("shop")
	blog, _ := st.FindProject("blog")
	if !strings.HasPrefix(shop.ID, "prj_") {
		t.Fatalf("shop has identifier %q, want a prj_ identifier", shop.ID)
	}
	if shop.ID == blog.ID {
		t.Fatalf("two projects share the identifier %q", shop.ID)
	}
}

func TestAnOldStateGainsProjectIdentifiersOnce(t *testing.T) {
	st := &State{
		Projects: []Project{{Name: "api", Repos: []string{"api"}}, {Name: "shop", Repos: []string{"web"}}},
		Sessions: []Session{{Name: "lead", Project: "shop", Repo: "web"}, {Name: "solo", Project: "api"}},
	}
	if !st.ensureProjectsLocked() {
		t.Fatal("an old state must be migrated")
	}
	api, shop := st.Projects[0], st.Projects[1]
	if api.ID == "" || shop.ID == "" || api.ID == shop.ID {
		t.Fatalf("projects must gain distinct identifiers: api %q, shop %q", api.ID, shop.ID)
	}
	if st.Sessions[0].ProjectID != shop.ID || st.Sessions[1].ProjectID != api.ID {
		t.Fatalf("sessions carry %q and %q, want %q and %q", st.Sessions[0].ProjectID, st.Sessions[1].ProjectID, shop.ID, api.ID)
	}
	if api.Name != "api" || !slices.Equal(api.Repos, []string{"api"}) || api.governed() {
		t.Fatalf("the personal project changed: %+v", api)
	}
	if st.ensureProjectsLocked() {
		t.Fatal("a second migration must change nothing")
	}
	if st.Projects[1].ID != shop.ID {
		t.Fatalf("shop changed identifier from %q to %q", shop.ID, st.Projects[1].ID)
	}
}

func TestTheSessionOfAProjectCarriesItsIdentifier(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"web"}}))
	must(t, st.AddProject(Project{Name: "blog", Repos: []string{"site"}}))
	shop, _ := st.FindProject("shop")
	blog, _ := st.FindProject("blog")
	must(t, st.AddSession(Session{Name: "lead", Project: "shop", Repo: "web"}))
	if got, _ := st.FindSession("lead"); got.ProjectID != shop.ID {
		t.Fatalf("lead carries %q, want %q", got.ProjectID, shop.ID)
	}
	if _, err := st.SetSessionProject("lead", "blog", "site", PersonActor(LocalPersonID)); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.FindSession("lead"); got.ProjectID != blog.ID || got.Project != "blog" {
		t.Fatalf("moved lead carries %q in %q, want %q in blog", got.ProjectID, got.Project, blog.ID)
	}
}
