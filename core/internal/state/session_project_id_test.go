package state

import (
	"errors"
	"testing"
)

func TestASessionFollowsItsProjectIdentifierOverAStaleName(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	shop, _ := st.FindProject("shop")
	st.Projects[0].Members = []ProjectMember{{Member: "sam", Role: ProjectRoleAdmin}}
	must(t, st.AddSessionInSlot(Session{Name: "alpha", Project: "old-shop", ProjectID: shop.ID, Repo: "api"}, nil))
	if got := st.SessionProjectName("alpha"); got != "shop" {
		t.Fatalf("the session shows project %q, want shop", got)
	}
	if err := st.RequireSessionProjectRole("alpha", PersonActor("lea"), ProjectRoleWrite); !errors.Is(err, ErrProjectNotMember) {
		t.Fatalf("a stranger must be refused on the project the identifier names, got %v", err)
	}
	if err := st.RequireSessionProjectRole("alpha", PersonActor("sam"), ProjectRoleWrite); err != nil {
		t.Fatalf("an admin of the project may write to its session: %v", err)
	}
}

func TestASessionHostMustBeAHostOfItsProject(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}, Hosts: []string{"build1"}}))
	shop, _ := st.FindProject("shop")
	must(t, st.AddSessionInSlot(Session{Name: "alpha", Project: "shop", ProjectID: shop.ID, Repo: "api"}, nil))
	if _, err := st.SessionProjectHost("alpha", LocalHost); !errors.Is(err, ErrProjectHostUnknown) {
		t.Fatalf("the local host must not be accepted by a project that lives on build1, got %v", err)
	}
	if host, err := st.SessionProjectHost("alpha", "build1"); err != nil || host != "build1" {
		t.Fatalf("the declared host must be accepted, got %q, %v", host, err)
	}
}
