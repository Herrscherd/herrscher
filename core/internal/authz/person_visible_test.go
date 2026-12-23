package authz

import "testing"

func TestPersonVisibleLetsACallerWithoutAPersonSeeEverySession(t *testing.T) {
	if !PersonVisible(Human(RoleMember), "session follow", "", "ana") {
		t.Fatal("a caller without a person does not see the session of ana")
	}
}

func TestPersonVisibleHidesAnotherPersonsSessionFromAMember(t *testing.T) {
	if PersonVisible(Human(RoleMember), "session follow", "bob", "ana") {
		t.Fatal("a member of bob sees the session of ana")
	}
}

func TestPersonVisibleInListLetsTheOwnerSeeEveryPerson(t *testing.T) {
	if !PersonVisibleInList(Human(RoleOwner), "bob", "ana") {
		t.Fatal("the owner does not see the session of ana in a list")
	}
}

func TestPersonVisibleInListHidesAnotherPersonsSessionFromAMember(t *testing.T) {
	if PersonVisibleInList(Human(RoleMember), "bob", "ana") {
		t.Fatal("a member of bob sees the session of ana in a list")
	}
}
