package authz

import "testing"

func TestASessionNeverApprovesRequestsChangesOrMerges(t *testing.T) {
	agent := SessionPrincipal("revue")
	for _, path := range [][]string{{"session", "pr", "approve"}, {"session", "pr", "request-changes"}, {"session", "pr", "merge"}} {
		for _, role := range []Role{RoleAgent, RoleSteward} {
			if ok, why := Decide(req(agent, path...), role); ok {
				t.Fatalf("%v allowed to a %s session: %+v", path, role, why)
			}
		}
	}
}

func TestAPersonWithAHumanRoleApprovesRequestsChangesAndMerges(t *testing.T) {
	person := Principal{ID: "ana"}
	for _, path := range [][]string{{"session", "pr", "approve"}, {"session", "pr", "request-changes"}, {"session", "pr", "merge"}} {
		for _, role := range []Role{RoleOwner, RoleOperator} {
			if ok, why := Decide(req(person, path...), role); !ok {
				t.Fatalf("%v refused to %s: %+v", path, role, why)
			}
		}
	}
}
