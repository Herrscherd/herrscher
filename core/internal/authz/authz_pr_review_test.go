package authz

import "testing"

func TestASessionNeverApprovesRequestsChangesOrMerges(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, path := range [][]string{{"session", "pr", "approve"}, {"session", "pr", "request-changes"}, {"session", "pr", "merge"}} {
		for _, holder := range []Holder{Agent(), Steward()} {
			if ok, why := Decide(req(session, path...), holder); ok {
				t.Fatalf("%v allowed to a session holding %v: %+v", path, holder, why)
			}
		}
	}
}

func TestAPersonWithAHumanRoleApprovesRequestsChangesAndMerges(t *testing.T) {
	person := Principal{ID: "ana"}
	for _, path := range [][]string{{"session", "pr", "approve"}, {"session", "pr", "request-changes"}, {"session", "pr", "merge"}} {
		for _, holder := range []Holder{Human(RoleOwner), Human(RoleOperator)} {
			if ok, why := Decide(req(person, path...), holder); !ok {
				t.Fatalf("%v refused to %v: %+v", path, holder, why)
			}
		}
	}
}
