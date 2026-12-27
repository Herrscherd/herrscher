package accessview

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestWhoisTellsThePersonItsRoleAndItsOrganisations(t *testing.T) {
	store, people := inhabited(t)
	if err := store.CreateOrg("oak", "sam"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetRole(sam, authz.RoleOperator.String(), ""); err != nil {
		t.Fatal(err)
	}
	for _, asked := range []struct {
		who  string
		want access.Identity
	}{
		{sam, access.Identity{Person: "sam", Role: "operator", Organisations: []string{"oak"}}},
		{rose, access.Identity{Role: "viewer"}},
	} {
		known, err := people.Whois(authz.Principal{ID: asked.who})
		if err != nil {
			t.Fatal(err)
		}
		if known.Person != asked.want.Person || known.Role != asked.want.Role || !slices.Equal(known.Organisations, asked.want.Organisations) || known.Organisations == nil {
			t.Errorf("Whois(%s) = %+v, want %+v", asked.who, known, asked.want)
		}
	}
}

func TestWhoisTakesTheLocalOperatorForTheLocalPerson(t *testing.T) {
	_, people := inhabited(t)
	if err := people.LinkOwner(authz.LocalPrincipal); err != nil {
		t.Fatal(err)
	}
	known, err := people.Whois(authz.Principal{ID: authz.LocalPrincipal})
	if err != nil || known.Person != authz.LocalPersonID || known.Role != "owner" {
		t.Errorf("Whois(local) = %+v, %v, want the local person as owner", known, err)
	}
}

func TestWhoisWithoutAStoreKnowsOnlyTheRole(t *testing.T) {
	known, err := Of(nil).Whois(authz.Principal{ID: rose})
	if err != nil || known.Person != "" || known.Role != "none" || known.Organisations == nil {
		t.Errorf("Whois without a store = %+v, %v, want the role none alone", known, err)
	}
}
