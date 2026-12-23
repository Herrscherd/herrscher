package authz

import "testing"

func TestPersonVisibleLetsACallerWithoutAPersonSeeEverySession(t *testing.T) {
	if !PersonVisible(Human(RoleMember), "session pr inbox", "", "ana") {
		t.Fatal("a caller without a person does not see the session of ana")
	}
}

func TestPersonVisibleHidesAnotherPersonsSessionFromAMember(t *testing.T) {
	if PersonVisible(Human(RoleMember), "session pr inbox", "bob", "ana") {
		t.Fatal("a member of bob sees the session of ana")
	}
}
