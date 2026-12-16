package authz

import (
	"strings"
	"testing"
)

func TestApproveDefaultsIsRefusedToEverySessionRole(t *testing.T) {
	session := SessionPrincipal("revue")
	request := Request{Principal: session, Path: strings.Fields(approveDefaults)}
	for _, role := range []Role{RoleAgent, RoleSteward} {
		if ok, _ := Decide(request, role); ok {
			t.Fatalf("%v may run %q from a session", role, approveDefaults)
		}
		if Escalable(request, role) {
			t.Fatalf("%v may put %q to the operator from a session", role, approveDefaults)
		}
	}
}
