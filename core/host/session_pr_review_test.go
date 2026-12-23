package host

import (
	"context"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const reviewerSession = "rev-1"

type reviewDelegate struct {
	contracts.Coordinator

	reviewer string
	err      error
	requests []contracts.DelegateRequest
}

func (d *reviewDelegate) Delegate(_ context.Context, req contracts.DelegateRequest) (string, error) {
	d.requests = append(d.requests, req)
	if d.err != nil {
		return "", d.err
	}
	return d.reviewer, nil
}

func reviewPRs(t *testing.T, st *state.State, client contracts.Forge, coord contracts.Coordinator) sessionPRs {
	t.Helper()
	registerTestForgeHost(t)
	prs := newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), st, coveringGate(t, prFixtureRepository), prForgeOpener(client), sessionPRForgeLimit, &sessionNotices{}, nil)
	prs.coord = &coordinatorSlot{coord: coord}
	return prs
}

func addReviewerSession(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name, ChannelID: "c"}, nil); err != nil {
		t.Fatal(err)
	}
}

func runningReviewOn(t *testing.T, st *state.State, author, commit string) {
	t.Helper()
	addReviewerSession(t, st, reviewerSession)
	review := &state.AgentReview{Session: reviewerSession, Incarnation: st.SessionIncarnation(reviewerSession), Agent: "reviewer", Commit: commit, State: state.AgentReviewRunning, At: time.Now()}
	if err := st.SetAgentReview(author, review); err != nil {
		t.Fatal(err)
	}
}

func reviewArgs(name, agent string) contracts.Input {
	return contracts.Input{Args: map[string]string{paramName: name, paramAgent: agent}}
}

func verdictCall(caller string, args map[string]string) (context.Context, contracts.Input) {
	ctx := withPrincipal(authz.Principal{ID: caller, Session: caller})
	return ctx, verdictInput("alpha", args)
}

func requireRefusalText(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
}

func sessionReview(t *testing.T, prs sessionPRs) *state.AgentReview {
	t.Helper()
	sess, err := prs.session("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return sess.AgentReview
}

func TestReviewDelegatesABriefAndRecordsTheRunningReview(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	addReviewerSession(t, st, reviewerSession)
	coord := &reviewDelegate{reviewer: reviewerSession}
	prs := reviewPRs(t, st, reviewFake(t), coord)
	if _, err := prs.requestReview(WithLocalOperator(t.Context()), reviewArgs("alpha", "reviewer")); err != nil {
		t.Fatal(err)
	}
	if len(coord.requests) != 1 {
		t.Fatalf("delegations = %d, want 1", len(coord.requests))
	}
	req := coord.requests[0]
	if req.FromSession != "alpha" || req.ToAgent != "reviewer" {
		t.Fatalf("delegation = from %q to %q, want alpha to reviewer", req.FromSession, req.ToAgent)
	}
	for _, want := range []string{"https://forge.example.test/acme/widget/pull/42", verdictRecordedHead} {
		if !strings.Contains(req.Task, want) {
			t.Fatalf("brief lacks %q:\n%s", want, req.Task)
		}
	}
	if strings.Contains(req.Task, "Titre") {
		t.Fatalf("brief carries the pull request title:\n%s", req.Task)
	}
	review := sessionReview(t, prs)
	if review == nil || review.Session != reviewerSession || review.State != state.AgentReviewRunning || review.Commit != verdictRecordedHead || review.Agent != "reviewer" {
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
				fake.pullRequest.State = contracts.PullRequestClosed
			},
			want: endText(t, clitext.SessionPRReviewEnded, clitext.Params{clitext.ParamNumber: prTestNumber, clitext.ParamState: "closed"}),
		},
		{
			name: "same commit already running",
			setup: func(t *testing.T, st *state.State, _ *fakeReviewForge) {
				t.Helper()
				runningReviewOn(t, st, "alpha", verdictRecordedHead)
			},
			want: endText(t, clitext.SessionPRReviewRunning, clitext.Params{clitext.ParamNumber: prTestNumber, clitext.ParamHead: verdictRecordedHead}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := verdictSession(t, verdictRecordedHead)
			fake := reviewFake(t)
			tc.setup(t, st, fake)
			coord := &reviewDelegate{reviewer: reviewerSession}
			_, err := reviewPRs(t, st, fake, coord).requestReview(WithLocalOperator(t.Context()), reviewArgs("alpha", "reviewer"))
			requireRefusalText(t, err, tc.want)
			if len(coord.requests) != 0 {
				t.Fatalf("delegations = %d, want none", len(coord.requests))
			}
		})
	}
}

func TestReviewRefusesAnUnknownAgentAndRecordsNothing(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	coord := &reviewDelegate{err: &UnknownError{Kind: kindAgent, Name: "ghost"}}
	prs := reviewPRs(t, st, reviewFake(t), coord)
	_, err := prs.requestReview(WithLocalOperator(t.Context()), reviewArgs("alpha", "ghost"))
	requireRefusalText(t, err, endText(t, clitext.SessionPRReviewAgentUnknown, clitext.Params{clitext.ParamAgent: "ghost"}))
	if review := sessionReview(t, prs); review != nil {
		t.Fatalf("review = %+v, want none", review)
	}
}

func TestVerdictComesOnlyFromTheRecordedReviewerOnItsCommit(t *testing.T) {
	st := verdictSession(t, verdictRecordedHead)
	runningReviewOn(t, st, "alpha", verdictRecordedHead)
	prs := reviewPRs(t, st, reviewFake(t), &reviewDelegate{})
	long := strings.Repeat("x", maxAgentReviewSummary+1)
	name := clitext.Params{clitext.ParamName: "alpha"}
	refusals := []struct {
		name   string
		caller string
		args   map[string]string
		want   string
	}{
		{
			"author", "alpha",
			map[string]string{paramVerdict: agentVerdictApprove, paramHead: verdictRecordedHead, paramSummary: "ok"},
			endText(t, clitext.SessionPRVerdictNotReviewer, name),
		},
		{
			"another child", "other",
			map[string]string{paramVerdict: agentVerdictApprove, paramHead: verdictRecordedHead, paramSummary: "ok"},
			endText(t, clitext.SessionPRVerdictNotReviewer, name),
		},
		{
			"moved head", reviewerSession,
			map[string]string{paramVerdict: agentVerdictApprove, paramHead: "2222222222222222222222222222222222222222", paramSummary: "ok"},
			endText(t, clitext.SessionPRVerdictHeadMismatch, clitext.Params{clitext.ParamHead: "2222222222222222222222222222222222222222", clitext.ParamReviewed: verdictRecordedHead}),
		},
		{
			"blank summary", reviewerSession,
			map[string]string{paramVerdict: agentVerdictApprove, paramHead: verdictRecordedHead, paramSummary: "  "},
			endText(t, clitext.SessionPRVerdictSummaryNeeded, nil),
		},
		{
			"summary too long", reviewerSession,
			map[string]string{paramVerdict: agentVerdictApprove, paramHead: verdictRecordedHead, paramSummary: long},
			endText(t, clitext.SessionPRVerdictSummaryLong, clitext.Params{clitext.ParamLimit: maxAgentReviewSummary}),
		},
		{
			"unknown verdict", reviewerSession,
			map[string]string{paramVerdict: "merge", paramHead: verdictRecordedHead, paramSummary: "ok"},
			endText(t, clitext.SessionPRVerdictUnknown, clitext.Params{clitext.ParamValue: "merge"}),
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			ctx, input := verdictCall(tc.caller, tc.args)
			_, err := prs.recordVerdict(ctx, input)
			requireRefusalText(t, err, tc.want)
			if review := sessionReview(t, prs); review.State != state.AgentReviewRunning {
				t.Fatalf("state = %v after refusal, want running", review.State)
			}
		})
	}
	ctx, input := verdictCall(reviewerSession, map[string]string{paramVerdict: agentVerdictApprove, paramHead: verdictRecordedHead, paramSummary: "rien à signaler"})
	if _, err := prs.recordVerdict(ctx, input); err != nil {
		t.Fatal(err)
	}
	review := sessionReview(t, prs)
	if review.State != state.AgentReviewApproved || review.Summary != "rien à signaler" {
		t.Fatalf("review = %+v, want approved with its summary", review)
	}
	_, err := prs.recordVerdict(ctx, input)
	requireRefusalText(t, err, endText(t, clitext.SessionPRVerdictDecided, clitext.Params{clitext.ParamNumber: prTestNumber}))
}

func TestAReviewHoldsTheUserOnlyWhileItIsRunningOrAskingChangesOnTheHead(t *testing.T) {
	head := verdictRecordedHead
	other := "2222222222222222222222222222222222222222"
	cases := []struct {
		name   string
		review *state.AgentReview
		want   bool
	}{
		{"no review", nil, false},
		{"running on head", &state.AgentReview{Commit: head, State: state.AgentReviewRunning}, true},
		{"changes on head", &state.AgentReview{Commit: head, State: state.AgentReviewChanges}, true},
		{"approved on head", &state.AgentReview{Commit: head, State: state.AgentReviewApproved}, false},
		{"running on a stale commit", &state.AgentReview{Commit: other, State: state.AgentReviewRunning}, false},
		{"changes on a stale commit", &state.AgentReview{Commit: other, State: state.AgentReviewChanges}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := state.PullRequestRecord{HeadSHA: head, Review: tc.review}
			if got := reviewHoldsUser(record); got != tc.want {
				t.Fatalf("reviewHoldsUser = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReviewViewFlagsAReviewOfAnOlderHead(t *testing.T) {
	review := &state.AgentReview{Session: reviewerSession, Agent: "reviewer", Commit: "aaa", State: state.AgentReviewApproved}
	if view := reviewViewOf(review, "aaa"); view == nil || view.Stale {
		t.Fatalf("view on the reviewed head = %+v, want not stale", view)
	}
	if view := reviewViewOf(review, "bbb"); view == nil || !view.Stale || view.State != "approved" {
		t.Fatalf("view on a moved head = %+v, want stale approved", view)
	}
	if view := reviewViewOf(nil, "bbb"); view != nil {
		t.Fatalf("view without review = %+v, want nil", view)
	}
}
