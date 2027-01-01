package host

import (
	"context"
	"testing"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addChildSession(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheReviewerGivesItsVerdictOnItsOwnSessionThroughTheAccessDecision(t *testing.T) {
	st := reviewedState(t)
	addChildSession(t, st, "other")
	pull := forgefake.OpenPull(t)
	head, err := contractsforge.ParseCommitSHA(reviewedHead)
	if err != nil {
		t.Fatal(err)
	}
	pull.HeadSHA = head
	needs := sessionforgetest.Needs(st, &forgefake.Fake{Pull: pull})
	delegate := func(_ context.Context, _ gateway.DelegateRequest, beforeSeed func(string) error) (string, error) {
		return reviewerSession, beforeSeed(reviewerSession)
	}
	h := authzHubOver(t, st, deskRegistry(t, st, needs, delegate))
	request := []string{"session", "pr", "review", "--name", "alpha", "--agent", "reviewer"}
	if _, err := h.Dispatch(WithLocalOperator(t.Context()), request); err != nil {
		t.Fatalf("the review request was refused: %v", err)
	}
	verdict := []string{"session", "pr", "verdict", "--name", reviewerSession, "--verdict", "approve", "--head", reviewedHead, "--summary", "rien à signaler"}
	for _, caller := range []string{"alpha", "other"} {
		kind, refused := hubRefusal(authz.WithPrincipal(t.Context(), authz.SessionPrincipal(caller)), h, verdict)
		if !refused || kind != authz.RefusalAttachOther {
			t.Fatalf("verdict by %s with --name=%s: refusal = %v (refused %v), want attach-other", caller, reviewerSession, kind, refused)
		}
	}
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal(reviewerSession))
	if _, err := h.door.authorize(ctx, verdict); err != nil {
		t.Fatalf("the reviewer's own verdict refused by the access decision: %v", err)
	}
	if _, err := h.Dispatch(ctx, verdict); err != nil {
		t.Fatalf("the reviewer's verdict was not recorded: %v", err)
	}
	review := requireReviewState(t, st, forge.AgentReviewApproved)
	if review.Summary != "rien à signaler" {
		t.Fatalf("review on the author's session = %+v, want approved with its summary", review)
	}
}
