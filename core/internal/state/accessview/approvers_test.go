package accessview

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func TestApproversGiveEachPersonTheRoleOfItsIdentities(t *testing.T) {
	store, people := inhabited(t)
	if err := people.LinkOwner(authz.LocalPrincipal); err != nil {
		t.Fatal(err)
	}
	if err := store.AddPerson(organisation.Person{ID: "ana", Name: "Ana", Identities: []string{"chat:ana"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddPerson(organisation.Person{ID: "nobody"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetRole("chat:ana", authz.RoleOperator.String(), ""); err != nil {
		t.Fatal(err)
	}
	approvers, err := people.Approvers()
	if err != nil {
		t.Fatal(err)
	}
	byPerson := make(map[string]authz.Approver)
	for _, approver := range approvers {
		byPerson[approver.Person] = approver
	}
	if _, listed := byPerson["nobody"]; listed {
		t.Fatal("a person with no identity is listed")
	}
	if _, listed := byPerson["sam"]; listed {
		t.Fatal("a person that answers nothing is listed")
	}
	want := map[string]authz.Approver{
		authz.LocalPersonID: {Person: authz.LocalPersonID, Name: authz.LocalPersonID, Holder: authz.Human(authz.RoleOwner)},
		"ana":               {Person: "ana", Name: "Ana", Holder: authz.Human(authz.RoleOperator)},
	}
	if len(byPerson) != len(want) {
		t.Fatalf("approvers = %v, want %v", approvers, want)
	}
	for person, expected := range want {
		if byPerson[person] != expected {
			t.Errorf("%s = %+v, want %+v", person, byPerson[person], expected)
		}
	}
}

func TestApproversOfAPersonWithAnOwnerIdentityIsOwner(t *testing.T) {
	store, people := inhabited(t)
	if _, err := store.SetRole(sam, authz.RoleOwner.String(), ""); err != nil {
		t.Fatal(err)
	}
	approvers, err := people.Approvers()
	if err != nil {
		t.Fatal(err)
	}
	for _, approver := range approvers {
		if approver.Person != "sam" {
			continue
		}
		if approver.Holder != authz.Human(authz.RoleOwner) {
			t.Fatalf("sam = %+v, want the owner", approver)
		}
		return
	}
	t.Fatal("sam is not listed")
}

func TestAMemberAndAViewerAnswerNothing(t *testing.T) {
	store, people := inhabited(t)
	for principal, role := range map[string]authz.Role{sam: authz.RoleMember, rose: authz.RoleViewer} {
		if _, err := store.SetRole(principal, role.String(), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddPerson(organisation.Person{ID: "rose", Identities: []string{rose}}); err != nil {
		t.Fatal(err)
	}
	approvers, err := people.Approvers()
	if err != nil {
		t.Fatal(err)
	}
	for _, approver := range approvers {
		if approver.Person == "sam" || approver.Person == "rose" {
			t.Fatalf("%s is listed as an approver", approver.Person)
		}
	}
}

func TestWithoutAStoreNobodyApproves(t *testing.T) {
	approvers, err := Of(nil).Approvers()
	if err != nil || len(approvers) != 0 {
		t.Fatalf("approvers = %v, %v", approvers, err)
	}
}

func TestTheLocalPersonOwnsThroughAnyIdentity(t *testing.T) {
	_, people := inhabited(t)
	if err := people.LinkOwner("chat:me"); err != nil {
		t.Fatal(err)
	}
	approvers, err := people.Approvers()
	if err != nil {
		t.Fatal(err)
	}
	for _, approver := range approvers {
		if approver.Person == authz.LocalPersonID {
			if approver.Holder != authz.Human(authz.RoleOwner) {
				t.Fatalf("local = %+v, want the owner", approver)
			}
			return
		}
	}
	t.Fatal("the local person is not listed")
}

func TestAPersonWithNoIdentityIsNotListed(t *testing.T) {
	store, people := inhabited(t)
	if _, err := store.SetRole(sam, authz.RoleOwner.String(), ""); err != nil {
		t.Fatal(err)
	}
	approvers, err := people.Approvers()
	if err != nil {
		t.Fatal(err)
	}
	for _, approver := range approvers {
		if approver.Person == authz.LocalPersonID {
			t.Fatalf("the local person with no identity is listed: %+v", approver)
		}
	}
}
