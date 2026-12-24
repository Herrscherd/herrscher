package approval_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type treeWhereHumansDecide bool

func (t treeWhereHumansDecide) HumanDecides([]string) (bool, bool) { return bool(t), true }

func TestWhoMayAnswerARequest(t *testing.T) {
	ordinary := approval.Request{Tool: "Bash", Subject: "git push"}
	forAna := approval.Request{Tool: "Bash", Subject: "git push", Person: "ana"}
	administers := approval.Request{Tool: "Bash", Subject: "herrscher role grant ana owner"}
	owner := authz.Human(authz.RoleOwner)
	operator := authz.Human(authz.RoleOperator)
	for _, asked := range []struct {
		name     string
		answerer approval.Answerer
		request  approval.Request
		may      bool
	}{
		{"an operator answers a request that names nobody", approval.Answerer{Holder: operator, Person: "bob"}, ordinary, true},
		{"an operator answers a request that names them", approval.Answerer{Holder: operator, Person: "ana"}, forAna, true},
		{"an operator does not answer for another person", approval.Answerer{Holder: operator, Person: "bob"}, forAna, false},
		{"an operator of no known person does not answer for one", approval.Answerer{Holder: operator}, forAna, false},
		{"an operator does not answer what only a human decides", approval.Answerer{Holder: operator, Person: "ana"}, administers, false},
		{"the owner answers for anybody", approval.Answerer{Holder: owner}, forAna, true},
		{"the owner answers what only a human decides", approval.Answerer{Holder: owner}, administers, true},
		{"a member answers nothing", approval.Answerer{Holder: authz.Human(authz.RoleMember), Person: "ana"}, forAna, false},
		{"nobody answers nothing", approval.Answerer{}, ordinary, false},
	} {
		if may := asked.answerer.MayAnswer(asked.request, treeWhereHumansDecide(true)); may != asked.may {
			t.Errorf("%s: %t", asked.name, may)
		}
	}
}
