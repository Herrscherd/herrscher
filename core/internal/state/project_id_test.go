package state

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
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
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddProject(projects.Project{Name: "blog", Repos: []string{"site"}}))
	shop, _ := st.FindProject("shop")
	blog, _ := st.FindProject("blog")
	if !strings.HasPrefix(shop.ID, "prj_") {
		t.Fatalf("shop has identifier %q, want a prj_ identifier", shop.ID)
	}
	if shop.ID == blog.ID {
		t.Fatalf("two projects share the identifier %q", shop.ID)
	}
}

func TestTheSessionOfAProjectCarriesItsIdentifier(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"web"}}))
	must(t, st.AddProject(projects.Project{Name: "blog", Repos: []string{"site"}}))
	shop, _ := st.FindProject("shop")
	blog, _ := st.FindProject("blog")
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "shop", Repo: "web"}, nil))
	if got, _ := st.FindSession("lead"); got.ProjectID != shop.ID {
		t.Fatalf("lead carries %q, want %q", got.ProjectID, shop.ID)
	}
	if _, err := st.SetSessionProject("lead", "blog", "site", authz.PersonActor(authz.LocalPersonID)); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.FindSession("lead"); got.ProjectID != blog.ID || got.Project != "blog" {
		t.Fatalf("moved lead carries %q in %q, want %q in blog", got.ProjectID, got.Project, blog.ID)
	}
}
