package authz

import (
	"strings"
	"testing"
)

func TestMCPWritesAreRefusedForSessionsWithoutReachingTheDesk(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Role{RoleAgent, RoleSteward} {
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
