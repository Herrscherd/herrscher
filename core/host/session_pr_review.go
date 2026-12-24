package host

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbPRReview          = "review"
	verbPRVerdict         = "verdict"
	paramVerdict          = "verdict"
	paramHead             = "head"
	maxAgentReviewSummary = 2000
	agentVerdictApprove   = "approve"
	agentVerdictChanges   = "changes"
)

var (
	errSessionPRReviewEnded     = sessionPRError{clitext.SessionPRReviewEnded}
	errSessionPRReviewRunning   = sessionPRError{clitext.SessionPRReviewRunning}
	errSessionPRReviewAgent     = sessionPRError{clitext.SessionPRReviewAgentUnknown}
	errSessionPRVerdictNoReview = sessionPRError{clitext.SessionPRVerdictNoReview}
	errSessionPRVerdictNotRev   = sessionPRError{clitext.SessionPRVerdictNotReviewer}
	errSessionPRVerdictDecided  = sessionPRError{clitext.SessionPRVerdictDecided}
	errSessionPRVerdictFailed   = sessionPRError{clitext.SessionPRVerdictFailed}
	errSessionPRVerdictHead     = sessionPRError{clitext.SessionPRVerdictHeadMismatch}
	errSessionPRVerdictUnknown  = sessionPRError{clitext.SessionPRVerdictUnknown}
	errSessionPRVerdictSummary  = sessionPRError{clitext.SessionPRVerdictSummaryNeeded}
	errSessionPRVerdictLong     = sessionPRError{clitext.SessionPRVerdictSummaryLong}
)

type recordingCoordinator interface {
	DelegateRecording(ctx context.Context, req contracts.DelegateRequest, beforeSeed func(reviewer string) error) (string, error)
}

type prReviewView struct {
	Session string    `json:"session"`
	Agent   string    `json:"agent"`
	Commit  string    `json:"commit"`
	State   string    `json:"state"`
	Summary string    `json:"summary,omitempty"`
	At      time.Time `json:"at"`
	Stale   bool      `json:"stale"`
}

func reviewViewOf(review *forge.AgentReview, head string) *prReviewView {
	if review == nil {
		return nil
	}
	return &prReviewView{
		Session: review.Session,
		Agent:   review.Agent,
		Commit:  review.Commit,
		State:   review.State.String(),
		Summary: review.Summary,
		At:      review.At,
		Stale:   review.Commit != head,
	}
}

func reviewHoldsUser(record forge.PullRequestRecord) bool {
	review := record.Review
	return review != nil && review.Commit == record.HeadSHA && (review.State == forge.AgentReviewRunning || review.State == forge.AgentReviewChanges)
}

func (p sessionPRs) reviewLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRReview), contracts.EffectSend, p.requestReview).Bound(sessionSpawnLimit).Role(contracts.RoleOperator).Stewards(contracts.SessionAsks).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramAgent, clitext.CmdParamSessionPRReviewAgent, true)
}

func (p sessionPRs) verdictLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRVerdict), contracts.EffectSend, p.recordVerdict).Bound(sessionPRForgeLimit).Sessions(contracts.SessionOwn).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramVerdict, clitext.CmdParamSessionPRVerdict, true).
		ValueParam(paramHead, clitext.CmdParamSessionPRHead, true).
		ValueParam(paramSummary, clitext.CmdParamSessionPRSummary, true)
}

func (p sessionPRs) requestReview(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	agent := strings.TrimSpace(input.Get(paramAgent))
	p.reviewStarts.Lock()
	defer p.reviewStarts.Unlock()
	forgeCtx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.target(forgeCtx, name, contracts.EffectRead)
	if err != nil {
		return contracts.Result{}, err
	}
	number := target.ref.Number()
	live, _, err := p.refresh(forgeCtx, target)
	if err != nil {
		return contracts.Result{}, err
	}
	stateText, err := p.stateWord(target.language, live.State)
	if err != nil {
		return contracts.Result{}, err
	}
	if live.State != contracts.PullRequestOpen {
		return contracts.Result{}, p.messages.Failure(target.language, errSessionPRReviewEnded, errSessionPRReviewEnded.key, clitext.Params{clitext.ParamNumber: number, clitext.ParamState: stateText})
	}
	head := live.HeadSHA.String()
	sess, err := p.session(name)
	if err != nil {
		return contracts.Result{}, err
	}
	if p.reviewRunningOn(sess, head) {
		return contracts.Result{}, p.messages.Failure(target.language, errSessionPRReviewRunning, errSessionPRReviewRunning.key, clitext.Params{clitext.ParamNumber: number, clitext.ParamHead: head})
	}
	brief, err := p.messages.Text(target.language, clitext.SessionPRReviewBrief, clitext.Params{
		clitext.ParamURL:    escapeLine(live.URL),
		clitext.ParamNumber: number,
		clitext.ParamName:   escapeLine(name),
		clitext.ParamBase:   escapeLine(live.Base),
		clitext.ParamHead:   head,
	})
	if err != nil {
		return contracts.Result{}, err
	}
	coord, err := p.recordingCoordinator()
	if err != nil {
		return contracts.Result{}, err
	}
	spawnCtx, cancelSpawn := context.WithTimeout(ctx, sessionSpawnLimit)
	defer cancelSpawn()
	var review *forge.AgentReview
	record := func(reviewer string) error {
		next := &forge.AgentReview{
			PullRequest: number,
			Session:     reviewer,
			Incarnation: p.store.SessionIncarnation(reviewer),
			Agent:       agent,
			Commit:      head,
			State:       forge.AgentReviewRunning,
			At:          time.Now(),
		}
		if saveErr := p.store.SetAgentReview(name, next); saveErr != nil {
			return saveErr
		}
		review = next
		return nil
	}
	reviewer, err := coord.DelegateRecording(spawnCtx, contracts.DelegateRequest{FromSession: name, ToAgent: agent, Task: brief}, record)
	if err != nil {
		if failErr := p.failReview(name, review); failErr != nil {
			return contracts.Result{}, p.failure(target.language, failErr)
		}
		if isUnknownAgent(err) {
			return contracts.Result{}, p.messages.Failure(target.language, errSessionPRReviewAgent, errSessionPRReviewAgent.key, clitext.Params{clitext.ParamAgent: escapeLine(agent)})
		}
		return contracts.Result{}, p.failure(target.language, err)
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRReviewStarted, clitext.Params{clitext.ParamName: reviewer, clitext.ParamNumber: number}))
}

func (p sessionPRs) reviewRunningOn(sess state.Session, head string) bool {
	running := p.store.SettleAgentReview(sess.PullRequestRecord().Review)
	return running != nil && running.State == forge.AgentReviewRunning && running.Commit == head
}

func (p sessionPRs) failReview(name string, review *forge.AgentReview) error {
	if review == nil {
		return nil
	}
	_, err := p.store.FailAgentReviewOf(name, *review)
	return err
}

func (p sessionPRs) recordVerdict(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	reviewer := authz.PrincipalFrom(ctx).Session
	name := input.Get(paramName)
	language := namedSessionLanguage(p.store, name, p.lang())
	if reviewer == "" || name != reviewer {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictNotRev, errSessionPRVerdictNotRev.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	author, review := p.reviewGivenBy(reviewer)
	if review == nil {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictNoReview, errSessionPRVerdictNoReview.key, clitext.Params{clitext.ParamName: escapeLine(reviewer)})
	}
	number := review.PullRequest
	if review.State == forge.AgentReviewFailed {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictFailed, errSessionPRVerdictFailed.key, clitext.Params{clitext.ParamNumber: number})
	}
	if review.State != forge.AgentReviewRunning {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictDecided, errSessionPRVerdictDecided.key, clitext.Params{clitext.ParamNumber: number})
	}
	head := strings.TrimSpace(input.Get(paramHead))
	if head != review.Commit {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictHead, errSessionPRVerdictHead.key, clitext.Params{clitext.ParamHead: escapeLine(head), clitext.ParamReviewed: review.Commit})
	}
	verdict, ok := parseAgentVerdict(input.Get(paramVerdict))
	if !ok {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictUnknown, errSessionPRVerdictUnknown.key, clitext.Params{clitext.ParamValue: escapeLine(input.Get(paramVerdict))})
	}
	summary := strings.TrimSpace(input.Get(paramSummary))
	if summary == "" {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictSummary, errSessionPRVerdictSummary.key, nil)
	}
	if utf8.RuneCountInString(summary) > maxAgentReviewSummary {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictLong, errSessionPRVerdictLong.key, clitext.Params{clitext.ParamLimit: maxAgentReviewSummary})
	}
	recorded, err := p.store.FinishAgentReview(author, reviewer, p.store.SessionIncarnation(reviewer), head, verdict, summary, time.Now())
	if err != nil {
		return contracts.Result{}, p.failure(language, err)
	}
	if !recorded {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRVerdictDecided, errSessionPRVerdictDecided.key, clitext.Params{clitext.ParamNumber: number})
	}
	word, err := p.reviewStateWord(language, verdict)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(p.messages.Text(language, clitext.SessionPRVerdictRecorded, clitext.Params{clitext.ParamNumber: number, clitext.ParamState: word}))
}

func (p sessionPRs) reviewGivenBy(reviewer string) (string, *forge.AgentReview) {
	sessions := p.store.SnapshotSessions()
	for idx := range sessions {
		review := p.store.SettleAgentReview(sessions[idx].AgentReview)
		if review != nil && review.Session == reviewer {
			return sessions[idx].Name, review
		}
	}
	return "", nil
}

func (p sessionPRs) recordingCoordinator() (recordingCoordinator, error) {
	if p.coord == nil || p.coord.coord == nil {
		return nil, errCoordinationNoCoordinator
	}
	coord, ok := p.coord.coord.(recordingCoordinator)
	if !ok {
		return nil, errCoordinationNoCoordinator
	}
	return coord, nil
}

func (p sessionPRs) reviewText(language i18n.Language, review *forge.AgentReview, head string) (string, error) {
	if review == nil {
		return "", nil
	}
	word, err := p.reviewStateWord(language, review.State)
	if err != nil {
		return "", err
	}
	text, err := p.reviewLineText(language, word, review)
	if err != nil {
		return "", err
	}
	if review.Commit == head {
		return text, nil
	}
	stale, err := p.messages.Text(language, clitext.SessionPRReviewStale, clitext.Params{clitext.ParamHead: review.Commit, clitext.ParamLive: head})
	if err != nil {
		return "", err
	}
	return text + "\n" + stale, nil
}

func (p sessionPRs) reviewLineText(language i18n.Language, word string, review *forge.AgentReview) (string, error) {
	if review.Summary == "" {
		return p.messages.Text(language, clitext.SessionPRReviewLine, clitext.Params{clitext.ParamState: word, clitext.ParamHead: review.Commit})
	}
	return p.messages.Text(language, clitext.SessionPRReviewLineSummary, clitext.Params{
		clitext.ParamState:   word,
		clitext.ParamHead:    review.Commit,
		clitext.ParamSummary: neutralizeTags(escapeLine(review.Summary)),
	})
}

func (p sessionPRs) reviewStateWord(language i18n.Language, review forge.AgentReviewState) (string, error) {
	return p.messages.Text(language, reviewStateKey(review), nil)
}

func reviewStateKey(review forge.AgentReviewState) clitext.Key {
	switch review {
	case forge.AgentReviewApproved:
		return clitext.SessionPRReviewStateApproved
	case forge.AgentReviewChanges:
		return clitext.SessionPRReviewStateChanges
	case forge.AgentReviewFailed:
		return clitext.SessionPRReviewStateFailed
	case forge.AgentReviewRunning:
		return clitext.SessionPRReviewStateRunning
	}
	return clitext.SessionPRReviewStateFailed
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

func isUnknownAgent(err error) bool {
	var unknown *UnknownError
	return errors.As(err, &unknown) && unknown.Kind == kindAgent
}

func (p sessionPRs) recordOf(sess state.Session) forge.PullRequestRecord {
	record := sess.PullRequestRecord()
	record.Review = p.store.SettleAgentReview(record.Review)
	return record
}

func neutralizeTags(text string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(text)
}

func sessionTableAfterRestart(messages *clitext.Messages, lang languageSource, store *state.State) (*sessionTable, error) {
	if _, err := store.FailRunningAgentReviews(); err != nil {
		return nil, err
	}
	sessions := newSessionTable(messages, lang, store)
	store.SetSessionLiveness(sessions.runLoopHeld)
	return sessions, nil
}
