package forgecmd_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const reviewerSession = "rev-1"

type reviewDelegate struct {
	reviewer string
	err      error
	seedErr  error
	onRecord func()
	requests []gateway.DelegateRequest
}

func (d *reviewDelegate) delegate(_ context.Context, req gateway.DelegateRequest, beforeSeed func(string) error) (string, error) {
	d.requests = append(d.requests, req)
	if d.err != nil {
		return "", d.err
	}
	if err := beforeSeed(d.reviewer); err != nil {
		return "", err
	}
	if d.onRecord != nil {
		d.onRecord()
	}
	if d.seedErr != nil {
		return "", d.seedErr
	}
	return d.reviewer, nil
}

type delegation = func(context.Context, gateway.DelegateRequest, func(string) error) (string, error)

type gatedDelegate struct {
	reviewer string
	entered  chan struct{}
	release  chan struct{}
	calls    atomic.Int32
}

func (d *gatedDelegate) delegate(_ context.Context, _ gateway.DelegateRequest, beforeSeed func(string) error) (string, error) {
	d.calls.Add(1)
	d.entered <- struct{}{}
	<-d.release
	if err := beforeSeed(d.reviewer); err != nil {
		return "", err
	}
	return d.reviewer, nil
}

func delegatingRegistry(t *testing.T, st *state.State, client contractsforge.Forge, start delegation) *cli.Registry {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	needs := commandNeeds(sessionforgetest.Needs(st, client))
	needs.Delegate = start
	return mounted(t, needs)
}

func askReview(t *testing.T, reg *cli.Registry, agent string) error {
	t.Helper()
	_, err := runPR(t, reg, "review", "--name", "alpha", "--agent", agent)
	return err
}

type verdictWords struct {
	verdict string
	head    string
	summary string
}

func approval(summary string) verdictWords {
	return verdictWords{verdict: "approve", head: verdictRecordedHead, summary: summary}
}

func giveVerdict(t *testing.T, reg *cli.Registry, caller string, given verdictWords) error {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: caller, Session: caller})
	_, err := dispatchText(ctx, reg, []string{"session", "pr", "verdict", "--name", caller, "--verdict", given.verdict, "--head", given.head, "--summary", given.summary})
	return err
}

func addReviewerSession(t *testing.T, st *state.State) {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: reviewerSession, ChannelID: "c"}, nil); err != nil {
		t.Fatal(err)
	}
}

func runningReviewOn(t *testing.T, st *state.State, commit string) {
	t.Helper()
	addReviewerSession(t, st)
	review := &forge.AgentReview{PullRequest: forgefake.Number, Session: reviewerSession, Incarnation: st.SessionIncarnation(reviewerSession), Agent: "reviewer", Commit: commit, State: forge.AgentReviewRunning, At: time.Now()}
	if err := st.SetAgentReview("alpha", review); err != nil {
		t.Fatal(err)
	}
}

func requireRefusalText(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
}

func sessionReview(st *state.State) *forge.AgentReview {
	sess, _ := st.FindSession("alpha")
	return sess.AgentReview
}

func TestReviewDelegatesABriefAndRecordsTheRunningReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st)
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if len(coord.requests) != 1 {
		t.Fatalf("delegations = %d, want 1", len(coord.requests))
	}
	req := coord.requests[0]
	if req.FromSession != "alpha" || req.ToAgent != "reviewer" {
		t.Fatalf("delegation = from %q to %q, want alpha to reviewer", req.FromSession, req.ToAgent)
	}
	for _, want := range []string{"https://forge.example.test/acme/widget/pull/42", verdictRecordedHead, "verdict --name=\"$HERRSCHER_SESSION\""} {
		if !strings.Contains(req.Task, want) {
			t.Fatalf("brief lacks %q:\n%s", want, req.Task)
		}
	}
	if strings.Contains(req.Task, "Titre") {
		t.Fatalf("brief carries the pull request title:\n%s", req.Task)
	}
	review := sessionReview(st)
	if review == nil || review.Session != reviewerSession || review.State != forge.AgentReviewRunning || review.Commit != verdictRecordedHead || review.Agent != "reviewer" {
		t.Fatalf("review = %+v, want running by %s on %s", review, reviewerSession, verdictRecordedHead)
	}
}

func TestReviewRefusesBeforeDelegatingWhenThePullRequestCannotBeReviewed(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, st *state.State, fake *fakeReviewForge)
		want  string
	}{
		{
			name: "closed",
			setup: func(_ *testing.T, _ *state.State, fake *fakeReviewForge) {
				fake.Pull.State = contracts.PullRequestClosed
			},
			want: englishText(t, clitext.SessionPRReviewEnded, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamState: "closed"}),
		},
		{
			name: "same commit already running",
			setup: func(t *testing.T, st *state.State, _ *fakeReviewForge) {
				t.Helper()
				runningReviewOn(t, st, verdictRecordedHead)
			},
			want: englishText(t, clitext.SessionPRReviewRunning, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictRecordedHead}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := verdictSession(t, verdictRecordedHead)
			fake := reviewFake(t)
			tc.setup(t, st, fake)
			coord := &reviewDelegate{reviewer: reviewerSession}
			err := askReview(t, delegatingRegistry(t, st, fake, coord.delegate), "reviewer")
			requireRefusalText(t, err, tc.want)
			if len(coord.requests) != 0 {
				t.Fatalf("delegations = %d, want none", len(coord.requests))
			}
		})
	}
}

func TestReviewRefusesAnUnknownAgentAndRecordsNothing(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	coord := &reviewDelegate{err: sessionforge.ErrUnknownAgent}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	err := askReview(t, reg, "ghost")
	requireRefusalText(t, err, englishText(t, clitext.SessionPRReviewAgentUnknown, clitext.Params{clitext.ParamAgent: "ghost"}))
	if review := sessionReview(st); review != nil {
		t.Fatalf("review = %+v, want none", review)
	}
}

func TestVerdictComesOnlyFromTheRecordedReviewerOnItsCommit(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	runningReviewOn(t, st, verdictRecordedHead)
	reg := delegatingRegistry(t, st, reviewFake(t), (&reviewDelegate{}).delegate)
	long := strings.Repeat("x", sessionforge.MaxReviewSummary+1)
	refusals := []struct {
		name   string
		caller string
		given  verdictWords
		want   string
	}{
		{
			"author without a review of its own", "alpha",
			approval("ok"),
			englishText(t, clitext.SessionPRVerdictNoReview, clitext.Params{clitext.ParamName: "alpha"}),
		},
		{
			"another child", "other",
			approval("ok"),
			englishText(t, clitext.SessionPRVerdictNoReview, clitext.Params{clitext.ParamName: "other"}),
		},
		{
			"moved head", reviewerSession,
			verdictWords{verdict: "approve", head: "2222222222222222222222222222222222222222", summary: "ok"},
			englishText(t, clitext.SessionPRVerdictHeadMismatch, clitext.Params{clitext.ParamHead: "2222222222222222222222222222222222222222", clitext.ParamReviewed: verdictRecordedHead}),
		},
		{
			"blank summary", reviewerSession,
			approval("  "),
			englishText(t, clitext.SessionPRVerdictSummaryNeeded, nil),
		},
		{
			"summary too long", reviewerSession,
			approval(long),
			englishText(t, clitext.SessionPRVerdictSummaryLong, clitext.Params{clitext.ParamLimit: sessionforge.MaxReviewSummary}),
		},
		{
			"unknown verdict", reviewerSession,
			verdictWords{verdict: "merge", head: verdictRecordedHead, summary: "ok"},
			englishText(t, clitext.SessionPRVerdictUnknown, clitext.Params{clitext.ParamValue: "merge"}),
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			requireRefusalText(t, giveVerdict(t, reg, tc.caller, tc.given), tc.want)
			if review := sessionReview(st); review.State != forge.AgentReviewRunning {
				t.Fatalf("state = %v after refusal, want running", review.State)
			}
		})
	}
	if err := giveVerdict(t, reg, reviewerSession, approval("rien à signaler")); err != nil {
		t.Fatal(err)
	}
	review := sessionReview(st)
	if review.State != forge.AgentReviewApproved || review.Summary != "rien à signaler" {
		t.Fatalf("review = %+v, want approved with its summary", review)
	}
	err := giveVerdict(t, reg, reviewerSession, approval("rien à signaler"))
	requireRefusalText(t, err, englishText(t, clitext.SessionPRVerdictDecided, clitext.Params{clitext.ParamNumber: forgefake.Number}))
}

func TestAReviewerThatGivesItsVerdictBeforeTheHandoffReturnsIsAccepted(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st)
	var reg *cli.Registry
	coord := &reviewDelegate{reviewer: reviewerSession}
	coord.onRecord = func() {
		if err := giveVerdict(t, reg, reviewerSession, approval("fine")); err != nil {
			t.Errorf("verdict given before the handoff returned was refused: %v", err)
		}
	}
	reg = delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if review := sessionReview(st); review == nil || review.State != forge.AgentReviewApproved {
		t.Fatalf("review = %+v, want approved by the early verdict", review)
	}
}

func TestAReviewWhoseLaunchFailsAfterItWasRecordedIsFailed(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	coord := &reviewDelegate{reviewer: reviewerSession, seedErr: errors.New("launch refused")}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err == nil {
		t.Fatal("a launch failure was reported as a started review")
	}
	if review := sessionReview(st); review == nil || review.State != forge.AgentReviewFailed || review.Commit != verdictRecordedHead {
		t.Fatalf("review = %+v, want failed on %s", review, verdictRecordedHead)
	}
}

func TestReviewDelegatesAgainWhenTheHeadMovedPastARunningReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	runningReviewOn(t, st, "2222222222222222222222222222222222222222")
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err != nil {
		t.Fatalf("review on a moved head refused: %v", err)
	}
	if len(coord.requests) != 1 {
		t.Fatalf("delegations = %d, want 1", len(coord.requests))
	}
}

func TestTwoSimultaneousReviewRequestsDelegateOnce(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st)
	coord := &gatedDelegate{reviewer: reviewerSession, entered: make(chan struct{}, 2), release: make(chan struct{})}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- askReview(t, reg, "reviewer") }()
	}
	<-coord.entered
	select {
	case <-coord.entered:
		close(coord.release)
		t.Fatal("a second review was delegated while the first was still starting")
	case <-time.After(200 * time.Millisecond):
	}
	close(coord.release)
	first, second := <-results, <-results
	if n := coord.calls.Load(); n != 1 {
		t.Fatalf("delegations = %d, want 1", n)
	}
	if (first == nil) == (second == nil) {
		t.Fatalf("results = %v and %v, want one review started and one refused", first, second)
	}
}

func TestALateVerdictOnAFailedReviewIsRefused(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	runningReviewOn(t, st, verdictRecordedHead)
	if ok, err := st.FailAgentReviewBy(reviewerSession, st.SessionIncarnation(reviewerSession)); !ok || err != nil {
		t.Fatalf("FailAgentReviewBy = %v, %v, want the review failed", ok, err)
	}
	reg := delegatingRegistry(t, st, reviewFake(t), (&reviewDelegate{}).delegate)
	err := giveVerdict(t, reg, reviewerSession, approval("late"))
	requireRefusalText(t, err, englishText(t, clitext.SessionPRVerdictFailed, clitext.Params{clitext.ParamNumber: forgefake.Number}))
}

func TestAFailedReviewCanBeRequestedAgainOnTheSameHead(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	runningReviewOn(t, st, verdictRecordedHead)
	if ok, err := st.FailAgentReviewBy(reviewerSession, st.SessionIncarnation(reviewerSession)); !ok || err != nil {
		t.Fatalf("FailAgentReviewBy = %v, %v, want the review failed", ok, err)
	}
	coord := &reviewDelegate{reviewer: reviewerSession}
	reg := delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err != nil {
		t.Fatalf("request on the same head after a failed review refused: %v", err)
	}
	if len(coord.requests) != 1 {
		t.Fatalf("delegations = %d, want 1", len(coord.requests))
	}
}

func TestALaunchFailureNeverOverwritesARecordedVerdict(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st)
	var reg *cli.Registry
	coord := &reviewDelegate{reviewer: reviewerSession, seedErr: errors.New("launch refused")}
	coord.onRecord = func() {
		if err := giveVerdict(t, reg, reviewerSession, approval("fine")); err != nil {
			t.Errorf("early verdict refused: %v", err)
		}
	}
	reg = delegatingRegistry(t, st, reviewFake(t), coord.delegate)
	if err := askReview(t, reg, "reviewer"); err == nil {
		t.Fatal("a launch failure was reported as a started review")
	}
	if review := sessionReview(st); review == nil || review.State != forge.AgentReviewApproved {
		t.Fatalf("review = %+v after a late failure, want the approved verdict kept", review)
	}
}
