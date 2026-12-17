package authz

import "testing"

func answering(principal Principal, path ...string) Request {
	return Request{Principal: principal, Path: path, AccessAnswer: true}
}

func TestAMemberOrViewerMayAnswerAnAccessQuestionWhateverTheRole(t *testing.T) {
	person := Principal{ID: "ana"}
	for _, path := range [][]string{{"approve", "allow"}, {"approve", "deny"}, {"session", "pick"}} {
		for _, role := range []Holder{Human(RoleMember), Human(RoleViewer)} {
			if ok, why := Decide(answering(person, path...), role); !ok {
				t.Fatalf("%v refused for %s answering an access question: %+v", path, role, why)
			}
		}
	}
}

func TestAMemberOrViewerIsRefusedAnOrdinaryApproval(t *testing.T) {
	person := Principal{ID: "ana"}
	for _, path := range [][]string{{"approve", "allow"}, {"approve", "deny"}, {"session", "pick"}} {
		for _, role := range []Holder{Human(RoleMember), Human(RoleViewer)} {
			if ok, _ := Decide(req(person, path...), role); ok {
				t.Fatalf("%v allowed for %s without an access question", path, role)
			}
		}
	}
}

func TestASessionNeverAnswersAnAccessQuestion(t *testing.T) {
	agent := SessionPrincipal("revue")
	for _, path := range [][]string{{"approve", "allow"}, {"approve", "deny"}, {"session", "pick"}} {
		if ok, _ := Decide(answering(agent, path...), Agent()); ok {
			t.Fatalf("an agent session answered %v", path)
		}
		if ok, _ := Decide(answering(agent, path...), Steward()); ok {
			t.Fatalf("a steward session answered %v", path)
		}
	}
}
