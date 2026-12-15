package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func ownedAnswerHub(t *testing.T, roles map[string]string, owners map[string]string) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}, {Name: "rival"}}, roles)
	h := authzHub(t, st, []string{"approve", "allow"}, []string{"approve", "deny"}, []string{"session", "pick"})
	h.approvals = newApprovalTable(io.Discard)
	for id, owner := range owners {
		h.approvals.m[id] = &pendingApproval{id: id, session: owner, req: approval.Request{Tool: "Bash"}, answer: make(chan approvalVerdict, 1), deadline: time.Now().Add(time.Hour)}
	}
	return h
}

func assertUnanswered(t *testing.T, h *hub, id string) {
	t.Helper()
	select {
	case verdict := <-h.approvals.m[id].answer:
		t.Fatalf("approval %s of another session was settled: %+v", id, verdict)
	default:
	}
}

var ownedApprovals = map[string]string{"mine": "lead", "kid": "worker", "foreign": "rival"}

func TestASessionNeverRunsApproveAllowOrDenyEvenOnItsOwnApproval(t *testing.T) {
	h := ownedAnswerHub(t, map[string]string{authz.SessionPrefix + "lead": "steward"}, ownedApprovals)
	ctx := withSessionPrincipal(context.Background(), "lead")
	for _, id := range []string{"mine", "kid", "foreign"} {
		for _, verb := range []string{"allow", "deny"} {
			_, err := h.authorize(ctx, []string{"approve", verb, id})
			refusal, typed := errors.AsType[*accessDeniedError](err)
			if !typed || refusal.Refusal.Kind != authz.RefusalNeverForSession {
				t.Fatalf("steward session ran approve %s %s: err = %v, want a never-for-session refusal", verb, id, err)
			}
		}
	}
	h = ownedAnswerHub(t, nil, ownedApprovals)
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "lead"), []string{"approve", "allow", "mine"}); err == nil {
		t.Fatal("an agent session answered its own approval with approve allow")
	}
}

func TestASessionPickSettlesNoApprovalOfAnotherSession(t *testing.T) {
	h := ownedAnswerHub(t, map[string]string{authz.SessionPrefix + "lead": "steward"}, ownedApprovals)
	ctx := withSessionPrincipal(context.Background(), "lead")
	value := approvalPickPrefix + "foreign:allow"
	if _, err := h.authorize(ctx, []string{"session", "pick", "--name", "rival", "--value", value}); err == nil {
		t.Fatal("steward picked an answer for an approval of a session outside its subtree")
	}
	answerApprovalPick(h.approvals, "lead", value)
	assertUnanswered(t, h, "foreign")
}

func TestTheOwnerAndTheOperatorAnswerAnyApproval(t *testing.T) {
	h := ownedAnswerHub(t, map[string]string{"chat:1": "owner", "chat:2": "operator"}, ownedApprovals)
	for _, claim := range []string{"chat:1", "chat:2"} {
		ctx := contracts.WithPrincipal(context.Background(), claim)
		if _, err := h.authorize(ctx, []string{"approve", "allow", "foreign"}); err != nil {
			t.Fatalf("%s refused an approval of another session: %v", claim, err)
		}
	}
	if _, err := h.authorize(WithLocalOperator(context.Background()), []string{"approve", "deny", "foreign"}); err != nil {
		t.Fatalf("the local operator refused an approval of another session: %v", err)
	}
}
