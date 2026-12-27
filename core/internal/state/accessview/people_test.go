package accessview

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	sam  = "chat:sam"
	rose = "chat:rose"
)

func inhabited(t *testing.T) (*state.State, People) {
	t.Helper()
	store := state.NewState(t.TempDir() + "/state.json")
	for _, person := range []organisation.Person{{ID: "sam", Identities: []string{sam}}, {ID: authz.LocalPersonID}} {
		if err := store.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	sessions := []state.Session{
		{Name: "lead", Person: "sam"},
		{Name: "worker", Person: "sam", Parent: "lead"},
		{Name: "grandchild", Person: "sam", Parent: "worker"},
		{Name: "house", Person: authz.LocalPersonID},
		{Name: "lobby", Guest: true},
	}
	for index := range sessions {
		if err := store.AddSessionInSlot(sessions[index], nil); err != nil {
			t.Fatal(err)
		}
	}
	return store, Of(store)
}

func TestWithoutAStoreNobodyIsKnown(t *testing.T) {
	people := Of(nil)
	if _, linked := people.Linked(sam); linked || people.OwnerOf("lead") != "" || people.Guest("lead") || people.Acting(authz.Principal{ID: sam}) != "" {
		t.Error("a missing store knows someone")
	}
	if !people.InSubtree("lead", "lead") || people.InSubtree("lead", "worker") {
		t.Error("without a store a session has only itself")
	}
	assignments, err := people.Assignments()
	mappings, mappingErr := people.Mappings()
	if err != nil || mappingErr != nil || len(assignments)+len(mappings) != 0 {
		t.Errorf("roles = %v, %v, %v, %v", assignments, mappings, err, mappingErr)
	}
}

func TestACallerActsForItsPerson(t *testing.T) {
	_, people := inhabited(t)
	for _, tc := range []struct {
		principal authz.Principal
		want      string
	}{
		{authz.Principal{ID: sam}, "sam"},
		{authz.SessionPrincipal("worker"), "sam"},
		{authz.SessionPrincipal("lobby"), ""},
		{authz.Principal{ID: rose}, ""},
		{authz.Principal{ID: authz.LocalPrincipal}, ""},
	} {
		if got := people.Acting(tc.principal); got != tc.want {
			t.Errorf("%s acts for %q, want %q", tc.principal.ID, got, tc.want)
		}
	}
}

func TestAPersonIsRequired(t *testing.T) {
	_, people := inhabited(t)
	if person, err := people.Required(authz.Principal{ID: authz.LocalPrincipal}); err != nil || person != authz.LocalPersonID {
		t.Errorf("the local operator = %q, %v", person, err)
	}
	if person, err := people.Required(authz.Principal{ID: rose}); err == nil {
		t.Errorf("an unknown identity acts for %q", person)
	}
}

func TestTheOwnerIsLinkedToTheLocalPerson(t *testing.T) {
	_, people := inhabited(t)
	if err := people.LinkOwner(rose); err != nil {
		t.Fatal(err)
	}
	if person, linked := people.Linked(rose); !linked || person != authz.LocalPersonID {
		t.Errorf("rose is linked to %q, %v", person, linked)
	}
	if err := people.LinkOwner(sam); err == nil {
		t.Error("the identity of someone else was taken")
	}
}

func TestAListShowsWhatTheCallerMaySee(t *testing.T) {
	_, people := inhabited(t)
	for _, tc := range []struct {
		name      string
		principal authz.Principal
		holder    authz.Holder
		want      []string
	}{
		{"a person", authz.Principal{ID: sam}, authz.Human(authz.RoleMember), []string{"lead", "worker", "grandchild", "lobby"}},
		{"an owner", authz.Principal{ID: sam}, authz.Human(authz.RoleOwner), []string{"lead", "worker", "grandchild", "house", "lobby"}},
		{"a session", authz.SessionPrincipal("worker"), authz.Agent(), []string{"worker", "grandchild"}},
	} {
		ctx := authz.WithHolder(authz.WithPrincipal(t.Context(), tc.principal), tc.holder)
		var seen []string
		for _, session := range []string{"lead", "worker", "grandchild", "house", "lobby"} {
			if people.Listed(ctx, session) {
				seen = append(seen, session)
			}
		}
		if !slices.Equal(seen, tc.want) {
			t.Errorf("%s sees %v, want %v", tc.name, seen, tc.want)
		}
	}
}

func TestTheSubtreeFollowsDelegationAndStopsOnACycle(t *testing.T) {
	store := state.NewState(t.TempDir() + "/state.json")
	sessions := []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead"},
		{Name: "grandchild", Parent: "worker"},
		{Name: "stranger"},
		{Name: "a", Parent: "b"},
		{Name: "b", Parent: "a"},
	}
	for index := range sessions {
		sessions[index].Person = authz.LocalPersonID
		if err := store.AddSessionInSlot(sessions[index], nil); err != nil {
			t.Fatal(err)
		}
	}
	people := Of(store)
	for target, want := range map[string][]string{
		"grandchild": {"grandchild", "worker", "lead"},
		"stranger":   {"stranger"},
		"a":          {"a", "b"},
	} {
		if got := people.lineage(target); !slices.Equal(got, want) {
			t.Errorf("lineage of %s = %v, want %v", target, got, want)
		}
	}
	if !people.InSubtree("lead", "grandchild") || people.InSubtree("grandchild", "lead") || people.InSubtree("stranger", "lead") {
		t.Error("a subtree holds a session, and those it delegated")
	}
}

func TestTheRoleOfACallerIsItsAssignment(t *testing.T) {
	store, people := inhabited(t)
	for principal, role := range map[string]string{sam: "operator", rose: "owner"} {
		if _, err := store.SetRole(principal, role, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		principal      authz.Principal
		owns, operates bool
	}{
		{authz.Principal{ID: rose}, true, true},
		{authz.Principal{ID: sam}, false, true},
		{authz.Principal{ID: "chat:zoe"}, false, false},
		{authz.SessionPrincipal("lead"), false, false},
	} {
		owns, ownsErr := people.Owns(tc.principal)
		operates, operatesErr := people.Operates(tc.principal)
		if err := errors.Join(ownsErr, operatesErr); err != nil || owns != tc.owns || operates != tc.operates {
			t.Errorf("%s owns %v and operates %v, %v, want %v and %v", tc.principal.ID, owns, operates, err, tc.owns, tc.operates)
		}
	}
}
