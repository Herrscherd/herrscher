package authz

import (
	"strings"
	"testing"
)

func TestMCPWritesAreRefusedForSessionsWithoutReachingTheDesk(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Holder{Agent(), Steward()} {
		for _, verb := range mcpWrites() {
			request := Request{Principal: session, Path: strings.Fields(verb)}
			if ok, _ := Decide(request, role); ok {
				t.Fatalf("%v may run %q", role, verb)
			}
			if Escalable(request, role) {
				t.Fatalf("%v may put %q to the operator", role, verb)
			}
		}
	}
}

func TestMCPHeaderIsRefusedOutrightToEverySessionRole(t *testing.T) {
	session := SessionPrincipal("revue")
	request := Request{Principal: session, Path: []string{"mcp", "header"}}
	for _, role := range []Holder{Agent(), Steward(), Human(RoleMember), Human(RoleViewer)} {
		if ok, _ := Decide(request, role); ok {
			t.Fatalf("%v may run mcp header from a session", role)
		}
		if Escalable(request, role) {
			t.Fatalf("%v may put mcp header to the operator, which would ask a human on every call", role)
		}
	}
}
