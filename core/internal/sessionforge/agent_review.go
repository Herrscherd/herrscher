package sessionforge

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	// MaxReviewSummary is the most characters a reviewer can write about a verdict.
	MaxReviewSummary = 2000

	agentVerdictApprove = "approve"
	agentVerdictChanges = "changes"
)

var (
	// ErrReviewEnded refuses to review a pull request that is no longer open.
	ErrReviewEnded = errors.New("pull request is no longer open")
	// ErrReviewRunning refuses a second review of a head that an agent already reviews.
	ErrReviewRunning = errors.New("an agent already reviews this head")
	// ErrUnknownAgent refuses a review by an agent that does not exist.
	ErrUnknownAgent = errors.New("unknown agent")
	// ErrNoCoordinator refuses a review while no session can be started for another one.
	ErrNoCoordinator = errors.New("no coordinator to start a reviewer")
	// ErrNotReviewer refuses a verdict on behalf of another session.
	ErrNotReviewer = errors.New("verdict comes from another session")
	// ErrNoReview refuses a verdict from a session that reviews nothing.
	ErrNoReview = errors.New("session reviews no pull request")
	// ErrReviewFailed refuses a verdict on a review that has failed.
	ErrReviewFailed = errors.New("review has failed")
	// ErrReviewDecided refuses a second verdict on a review.
	ErrReviewDecided = errors.New("review is already decided")
	// ErrReviewHead refuses a verdict on another commit than the reviewed one.
	ErrReviewHead = errors.New("verdict is about another commit")
	// ErrVerdictUnknown refuses a word that is not a verdict.
	ErrVerdictUnknown = errors.New("not a verdict")
	// ErrSummaryNeeded refuses a verdict without its reasons.
	ErrSummaryNeeded = errors.New("verdict has no summary")
	// ErrSummaryLong refuses a summary longer than MaxReviewSummary.
	ErrSummaryLong = errors.New("summary is too long")
)

// Reviewing is a review that has started: the session of the reviewer and the pull request.
type Reviewing struct {
	Reviewer string
	Number   int
}

// AgentVerdict is what a reviewer decides, in its own words.
type AgentVerdict struct {
	Head    string
	Verdict string
	Summary string
	Axes    string
}

// RequestReview has delegate start a session of agent that reviews the pull request of the session name.
func (d *Desk) RequestReview(ctx context.Context, name, agent string, delegate Delegate) (Reviewing, error) {
	d.reviewStarts.Lock()
	defer d.reviewStarts.Unlock()
	number, live, err := d.reviewable(ctx, name)
	if err != nil {
		return Reviewing{}, err
	}
	head := live.HeadSHA.String()
	brief, err := d.needs.Messages.Text(d.needs.Language(name), clitext.SessionPRReviewBrief, clitext.Params{
		clitext.ParamURL:    termpaint.Escape(live.URL).String(),
		clitext.ParamNumber: number,
		clitext.ParamName:   termpaint.Escape(name).String(),
		clitext.ParamBase:   termpaint.Escape(live.Base).String(),
		clitext.ParamHead:   head,
	})
	if err != nil {
		return Reviewing{}, err
	}
	asked := forge.AgentReview{PullRequest: number, Agent: strings.TrimSpace(agent), Commit: head, State: forge.AgentReviewRunning}
	reviewer, err := d.startReview(ctx, name, brief, asked, delegate)
	return Reviewing{Reviewer: reviewer, Number: number}, err
}

func (d *Desk) reviewable(ctx context.Context, name string) (int, contractsforge.PullRequest, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return 0, contractsforge.PullRequest{}, err
	}
	number := subject.ref.Number()
	live, _, err := d.refresh(ctx, subject)
	if err != nil {
		return 0, contractsforge.PullRequest{}, err
	}
	if live.State != contracts.PullRequestOpen {
		return 0, contractsforge.PullRequest{}, refuse(ErrReviewEnded, Facts{Number: number, State: live.State})
	}
	sess, err := d.session(name)
	if err != nil {
		return 0, contractsforge.PullRequest{}, err
	}
	head := live.HeadSHA.String()
	if sess.PullRequest.Review.RunningOn(head) {
		return 0, contractsforge.PullRequest{}, refuse(ErrReviewRunning, Facts{Number: number, Head: head})
	}
	return number, live, nil
}

func (d *Desk) startReview(ctx context.Context, name, brief string, asked forge.AgentReview, delegate Delegate) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, d.needs.SpawnLimit)
	defer cancel()
	recorded := false
	reviewer, err := delegate(ctx, gateway.DelegateRequest{FromSession: name, ToAgent: asked.Agent, Task: brief}, func(reviewer string) error {
		asked.Session = reviewer
		asked.Incarnation = d.needs.Store.SessionIncarnation(reviewer)
		asked.At = d.needs.Clock.Now()
		started := asked
		if err := d.needs.Store.SetAgentReview(name, &started); err != nil {
			return err
		}
		recorded = true
		return nil
	})
	if err == nil {
		return reviewer, nil
	}
	if recorded {
		if _, failErr := d.needs.Store.FailAgentReviewOf(name, asked); failErr != nil {
			return "", failErr
		}
	}
	if errors.Is(err, ErrUnknownAgent) {
		return "", refuse(err, Facts{Value: asked.Agent})
	}
	return "", err
}

// RecordVerdict records what the session reviewer decides on the pull request it reviews. The
// verdict names a session, which must be the reviewer itself.
func (d *Desk) RecordVerdict(reviewer, name string, given AgentVerdict) (int, forge.AgentReviewState, error) {
	if reviewer == "" || name != reviewer {
		return 0, 0, refuse(ErrNotReviewer, Facts{Session: name})
	}
	author, review := d.reviewGivenBy(reviewer)
	if review == nil {
		return 0, 0, refuse(ErrNoReview, Facts{Session: reviewer})
	}
	number := review.PullRequest
	if review.State == forge.AgentReviewFailed {
		return 0, 0, refuse(ErrReviewFailed, Facts{Number: number})
	}
	if !review.Running() {
		return 0, 0, refuse(ErrReviewDecided, Facts{Number: number})
	}
	verdict, summary, axes, err := given.on(review.Commit)
	if err != nil {
		return 0, 0, err
	}
	incarnation := d.needs.Store.SessionIncarnation(reviewer)
	recorded, err := d.needs.Store.FinishAgentReview(author, reviewer, incarnation, review.Commit, verdict, summary, axes, d.needs.Clock.Now())
	if err != nil {
		return 0, 0, err
	}
	if !recorded {
		return 0, 0, refuse(ErrReviewDecided, Facts{Number: number})
	}
	return number, verdict, nil
}

func (v AgentVerdict) on(reviewed string) (forge.AgentReviewState, string, []forge.AxisRemarks, error) {
	head := strings.TrimSpace(v.Head)
	if head != reviewed {
		return 0, "", nil, refuse(ErrReviewHead, Facts{Head: head, Reviewed: reviewed})
	}
	verdict, ok := parseAgentVerdict(v.Verdict)
	if !ok {
		return 0, "", nil, refuse(ErrVerdictUnknown, Facts{Value: v.Verdict})
	}
	summary := strings.TrimSpace(v.Summary)
	if summary == "" {
		return 0, "", nil, ErrSummaryNeeded
	}
	if utf8.RuneCountInString(summary) > MaxReviewSummary {
		return 0, "", nil, ErrSummaryLong
	}
	axes, err := forge.ParseAxes(v.Axes)
	if err != nil {
		return 0, "", nil, refuseAxis(err)
	}
	return verdict, summary, axes, nil
}

func refuseAxis(err error) error {
	var malformed *forge.AxisError
	if errors.As(err, &malformed) {
		return refuse(err, Facts{Value: malformed.Word})
	}
	return err
}

func parseAgentVerdict(word string) (forge.AgentReviewState, bool) {
	switch word {
	case agentVerdictApprove:
		return forge.AgentReviewApproved, true
	case agentVerdictChanges:
		return forge.AgentReviewChanges, true
	}
	return 0, false
}

func (d *Desk) reviewGivenBy(reviewer string) (string, *forge.AgentReview) {
	sessions := d.needs.Store.ForgeSessions()
	for index := range sessions {
		if review := sessions[index].AgentReview; review != nil && review.Session == reviewer {
			return sessions[index].Name, review
		}
	}
	return "", nil
}
