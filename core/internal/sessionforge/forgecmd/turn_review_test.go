package forgecmd_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const turnStopWait = 10 * time.Second

func turnDuo() sessionforge.Duo {
	return sessionforge.Duo{AfterTurn: true, Reviewer: preReviewAgent}
}

func turnDesk(t *testing.T, st *state.State, duo sessionforge.Duo) *sessionforge.Desk {
	t.Helper()
	return turnDeskWithin(t, st, duo, 0)
}

func turnDeskWithin(t *testing.T, st *state.State, duo sessionforge.Duo, spawnLimit time.Duration) *sessionforge.Desk {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	needs := sessionforgetest.Needs(st, &forgefake.Fake{})
	needs.Duo = func() sessionforge.Duo { return duo }
	if spawnLimit > 0 {
		needs.SpawnLimit = spawnLimit
	}
	return sessionforge.NewDesk(needs)
}

func aheadClone(t *testing.T) string {
	t.Helper()
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Commit(t, dir, "change\n")
	return dir
}

func readyTurn(t *testing.T) (*state.State, string) {
	t.Helper()
	dir := aheadClone(t)
	return sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: dir, Agent: "builder"}), dir
}

func assertNoTurnReview(t *testing.T, desk *sessionforge.Desk, fromSession bool, coord *reviewDelegate) {
	t.Helper()
	if err := desk.ReviewAfterTurn(t.Context(), "alpha", fromSession, coord.delegate); err != nil {
		t.Fatalf("turn review = %v, want none and no error", err)
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d, want none", len(coord.requests))
	}
}

func TestTurnReviewStartsOnTheHeadOfAReadySession(t *testing.T) {
	st, dir := readyTurn(t)
	addReviewerSession(t, st)
	coord := &reviewDelegate{reviewer: reviewerSession}

	if err := turnDesk(t, st, turnDuo()).ReviewAfterTurn(t.Context(), "alpha", false, coord.delegate); err != nil {
		t.Fatal(err)
	}
	if len(coord.requests) != 1 || coord.requests[0].ToAgent != preReviewAgent {
		t.Fatalf("delegations = %+v, want one to the default reviewer", coord.requests)
	}
	if task := coord.requests[0].Task; !strings.Contains(task, "Head commit: "+headOf(t, dir)) {
		t.Fatalf("brief = %q, want the head commit", task)
	}
	if got := sessionReview(st); got == nil || got.Commit != headOf(t, dir) || got.State != forge.AgentReviewRunning {
		t.Fatalf("review = %+v, want a running review of the head", got)
	}
}

func TestTurnReviewNeverStartsForATurnAnotherSessionStarted(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), true, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewNeedsTheTurnMoment(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, sessionforge.Duo{BeforePullRequest: true, Reviewer: preReviewAgent}), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewNeedsADefaultReviewer(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, sessionforge.Duo{AfterTurn: true}), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewIsSkippedWhenTheReviewerIsTheSessionsAgent(t *testing.T) {
	dir := aheadClone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: dir, Agent: preReviewAgent})
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewIsSkippedForADelegatedSession(t *testing.T) {
	dir := aheadClone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: dir, Agent: "builder", Parent: "lead"})
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewNeedsAnIsolatedWorktree(t *testing.T) {
	dir := aheadClone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: aheadClone(t), Agent: "builder"})
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewIsSkippedForARemoteSession(t *testing.T) {
	dir := aheadClone(t)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: dir, Agent: "builder", Host: "far-host"})
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewWaitsForACleanWorktree(t *testing.T) {
	st, dir := readyTurn(t)
	sessionforgetest.Write(t, dir, "uncommitted\n")
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewWaitsForUntrackedFilesToBeCommitted(t *testing.T) {
	st, dir := readyTurn(t)
	if err := os.WriteFile(filepath.Join(dir, "draft.txt"), []byte("draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewNeedsACommitAheadOfTheBase(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Git(t, dir, "checkout", "-q", sessionforgetest.Base)
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Worktree: dir, Agent: "builder"})
	addReviewerSession(t, st)

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewNeverReviewsTheSameHeadTwice(t *testing.T) {
	st, dir := readyTurn(t)
	addReviewerSession(t, st)
	if err := st.SetAgentReview("alpha", &forge.AgentReview{Session: reviewerSession, Agent: preReviewAgent, Commit: headOf(t, dir), State: forge.AgentReviewApproved, At: time.Now()}); err != nil {
		t.Fatal(err)
	}

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewWaitsForARunningReview(t *testing.T) {
	st, _ := readyTurn(t)
	runningReviewOn(t, st, "older-commit")

	assertNoTurnReview(t, turnDesk(t, st, turnDuo()), false, &reviewDelegate{reviewer: reviewerSession})
}

func TestTurnReviewFailureToStartIsReturnedAndDoesNotRecord(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)
	coord := &reviewDelegate{err: errors.New("launch refused")}

	if err := turnDesk(t, st, turnDuo()).ReviewAfterTurn(t.Context(), "alpha", false, coord.delegate); err == nil {
		t.Fatal("failed start returned no error")
	}
	if got := sessionReview(st); got != nil && got.State == forge.AgentReviewRunning {
		t.Fatalf("review = %+v, want none running after a failed start", got)
	}
}

func TestTurnReviewsStopCancelsAndWaitsForTheStartInFlight(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)
	reviews := sessionforge.NewTurnReviews(turnDeskWithin(t, st, turnDuo(), time.Hour), slog.New(slog.DiscardHandler))
	entered := make(chan struct{})
	reviews.Bind(func(ctx context.Context, _ gateway.DelegateRequest, _ func(string) error) (string, error) {
		close(entered)
		<-ctx.Done()
		return "", ctx.Err()
	})
	reviews.AtTurnEnd("alpha", false)
	select {
	case <-entered:
	case <-time.After(turnStopWait):
		t.Fatal("the turn review never started")
	}

	select {
	case <-reviews.Stop():
	case <-time.After(turnStopWait):
		t.Fatal("stop did not wait for the turn review to end")
	}
}

func TestTurnReviewsStartNothingOnceStopped(t *testing.T) {
	st, _ := readyTurn(t)
	addReviewerSession(t, st)
	reviews := sessionforge.NewTurnReviews(turnDesk(t, st, turnDuo()), slog.New(slog.DiscardHandler))
	coord := &reviewDelegate{reviewer: reviewerSession}
	reviews.Bind(coord.delegate)
	select {
	case <-reviews.Stop():
	case <-time.After(turnStopWait):
		t.Fatal("stop did not end with nothing running")
	}

	reviews.AtTurnEnd("alpha", false)
	select {
	case <-reviews.Stop():
	case <-time.After(turnStopWait):
		t.Fatal("stop did not end after a stopped start")
	}
	if len(coord.requests) != 0 {
		t.Fatalf("delegations = %d after stop, want none", len(coord.requests))
	}
}
