package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func reviewAccessHub(t *testing.T, st *state.State, coord contracts.Coordinator) (*hub, sessionPRs) {
	t.Helper()
	prs := reviewPRs(t, st, reviewFake(t), coord)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountForgeAndVerbs(reg, prs); err != nil {
		t.Fatal(err)
	}
	return authzHubOver(t, st, reg), prs
}

func addChildSession(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheReviewerGivesItsVerdictOnItsOwnSessionThroughTheAccessDecision(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st)
	addChildSession(t, st, "other")
	h, prs := reviewAccessHub(t, st, &reviewDelegate{reviewer: reviewerSession})
	request := []string{"session", "pr", "review", "--name", "alpha", "--agent", "reviewer"}
	if _, err := h.Dispatch(WithLocalOperator(t.Context()), request); err != nil {
		t.Fatalf("the review request was refused: %v", err)
	}
	verdict := []string{"session", "pr", "verdict", "--name", reviewerSession, "--verdict", agentVerdictApprove, "--head", verdictRecordedHead, "--summary", "rien à signaler"}
	for _, caller := range []string{"alpha", "other"} {
		kind, refused := hubRefusal(authz.WithPrincipal(t.Context(), authz.SessionPrincipal(caller)), h, verdict)
		if !refused || kind != authz.RefusalAttachOther {
			t.Fatalf("verdict by %s with --name=%s: refusal = %v (refused %v), want attach-other", caller, reviewerSession, kind, refused)
		}
	}
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal(reviewerSession))
	if _, err := h.authorize(ctx, verdict); err != nil {
		t.Fatalf("the reviewer's own verdict refused by the access decision: %v", err)
	}
	if _, err := h.Dispatch(ctx, verdict); err != nil {
		t.Fatalf("the reviewer's verdict was not recorded: %v", err)
	}
	review := sessionReview(t, prs)
	if review.State != forge.AgentReviewApproved || review.Summary != "rien à signaler" {
		t.Fatalf("review on the author's session = %+v, want approved with its summary", review)
	}
}
