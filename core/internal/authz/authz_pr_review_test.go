package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

func TestASessionNeverApprovesRequestsChangesOrMerges(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, path := range [][]string{{"session", "pr", "approve"}, {"session", "pr", "request-changes"}, {"session", "pr", "merge"}} {
		rule := Rule{Role: contracts.RoleOperator, Level: contracts.LevelSend, Sessions: command.SessionAsks, Stewards: command.SessionAsks}
		if path[2] == "merge" {
			rule.Level = contracts.LevelAdmin
		}
		for _, holder := range []Holder{Agent(), Steward()} {
			request := req(session, path...)
			request.Rule = rule
			if ok, why := Decide(request, holder); ok {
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
