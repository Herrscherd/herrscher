package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

const (
	reviewerSession = "alpha-review"
	reviewedHead    = "1111111111111111111111111111111111111111"
)

func reviewedState(t *testing.T) *state.State {
	t.Helper()
	st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
	if err := st.RecordPullRequest(sessionforgetest.Session, forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: reviewedHead}); err != nil {
		t.Fatal(err)
	}
	addChildSession(t, st, reviewerSession)
	return st
}

func runningReviewState(t *testing.T) *state.State {
	t.Helper()
	st := reviewedState(t)
	review := &forge.AgentReview{PullRequest: forgefake.Number, Session: reviewerSession, Incarnation: st.SessionIncarnation(reviewerSession), Agent: "reviewer", Commit: reviewedHead, State: forge.AgentReviewRunning, At: time.Now()}
	if err := st.SetAgentReview(sessionforgetest.Session, review); err != nil {
		t.Fatal(err)
	}
	return st
}

func requireReviewState(t *testing.T, st *state.State, want forge.AgentReviewState) *forge.AgentReview {
	t.Helper()
	session, _ := st.FindSession(sessionforgetest.Session)
	if session.AgentReview == nil || session.AgentReview.State != want {
		t.Fatalf("review = %+v, want %s", session.AgentReview, want)
	}
	return session.AgentReview
}

func TestTheTurnEndOfAReviewerWithoutVerdictFailsItsReview(t *testing.T) {
	st := runningReviewState(t)
	h := hubWarningInto(t, st, t.TempDir(), &warntest.Buffer{})
	reviewer, _ := st.FindSession(reviewerSession)
	h.markTurnFinishedOf(reviewer, "turn-1", "")
	requireReviewState(t, st, forge.AgentReviewFailed)
}

func TestAnInterruptedReviewerTurnFailsItsReview(t *testing.T) {
	st := runningReviewState(t)
	h := hubWarningInto(t, st, t.TempDir(), &warntest.Buffer{})
	reviewer, _ := st.FindSession(reviewerSession)
	d := testDriver(driverNeeds{name: "main", sink: h.liveSink(t.Context(), reviewer)})
	d.signature.Open("turn-1")
	finishTurn(d, "", contracts.TurnInterrupted)
	requireReviewState(t, st, forge.AgentReviewFailed)
}

func TestARestartFailsTheReviewsLeftRunning(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	st := runningReviewState(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := RunHub(ctx, clitext.NewMessages(), nil, nil, Options{StatePath: st.Path(), Runtime: isolatedRuntimeDir(t), Warnings: io.Discard})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunHub returned %v, want the cancellation of its run context", err)
	}
	restarted, err := state.LoadState(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	requireReviewState(t, restarted, forge.AgentReviewFailed)
}
