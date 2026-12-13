package authz

import "testing"

func TestAnAgentMayAskForAConnectionButNotChangeIt(t *testing.T) {
	agent := SessionPrincipal("revue")
	if ok, why := Decide(req(agent, "connection", "request"), RoleAgent); !ok {
		t.Fatalf("agent refused connection request: %+v", why)
	}
	for _, path := range [][]string{{"connection", "share"}, {"connection", "unshare"}, {"connection", "add"}, {"connection", "revoke"}} {
		if ok, _ := Decide(req(agent, path...), RoleAgent); ok {
			t.Fatalf("agent may run %v", path)
		}
		if Escalable(Request{Principal: agent, Path: path}, RoleAgent) {
			t.Fatalf("%v is escalated to the operator for an agent", path)
		}
	}
}

func TestAMemberMayAskForAConnectionAndAViewerMayNot(t *testing.T) {
	person := Principal{ID: "ana"}
	if ok, why := Decide(req(person, "connection", "request"), RoleMember); !ok {
		t.Fatalf("member refused connection request: %+v", why)
	}
	if ok, _ := Decide(req(person, "connection", "request"), RoleViewer); ok {
		t.Fatal("viewer may ask for a connection")
	}
}
