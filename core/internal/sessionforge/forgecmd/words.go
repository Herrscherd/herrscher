package forgecmd

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func (c commands) stateWord(language i18n.Language, state contracts.PullRequestState) (string, error) {
	if _, err := state.MarshalText(); err != nil {
		return c.unknownWord(language, state.String())
	}
	return c.say(language, clitext.PullRequestStateKey(state, false), nil)
}

func (c commands) mergeWord(language i18n.Language, merge contracts.MergeState) (string, error) {
	switch merge {
	case contracts.MergeStateUnknown:
		return c.say(language, clitext.SessionPRMergeUnknown, nil)
	case contracts.MergeStateClean:
		return c.say(language, clitext.SessionPRMergeClean, nil)
	case contracts.MergeStateConflicting:
		return c.say(language, clitext.SessionPRMergeConflicting, nil)
	case contracts.MergeStateBlocked:
		return c.say(language, clitext.SessionPRMergeBlocked, nil)
	case contracts.MergeStateBehind:
		return c.say(language, clitext.SessionPRMergeBehind, nil)
	case contracts.MergeStateDraft:
		return c.say(language, clitext.SessionPRStateDraft, nil)
	}
	return c.unknownWord(language, merge.String())
}

func (c commands) checkWord(language i18n.Language, check contracts.Check) (string, error) {
	if conclusion, done := check.Concluded(); done {
		return c.conclusionWord(language, conclusion)
	}
	switch check.Status {
	case contracts.CheckQueued:
		return c.say(language, clitext.SessionPRCheckQueued, nil)
	case contracts.CheckInProgress:
		return c.say(language, clitext.SessionPRCheckInProgress, nil)
	case contracts.CheckCompleted:
		return c.say(language, clitext.SessionPRCheckCompleted, nil)
	}
	return c.unknownWord(language, check.Status.String())
}

func (c commands) conclusionWord(language i18n.Language, conclusion contracts.CheckConclusion) (string, error) {
	switch conclusion {
	case contracts.ConclusionNone:
		return c.say(language, clitext.SessionPRConclusionNone, nil)
	case contracts.ConclusionSuccess:
		return c.say(language, clitext.SessionPRConclusionSuccess, nil)
	case contracts.ConclusionFailure:
		return c.say(language, clitext.SessionPRConclusionFailure, nil)
	case contracts.ConclusionNeutral:
		return c.say(language, clitext.SessionPRConclusionNeutral, nil)
	case contracts.ConclusionCancelled:
		return c.say(language, clitext.SessionPRConclusionCancel, nil)
	case contracts.ConclusionSkipped:
		return c.say(language, clitext.SessionPRConclusionSkipped, nil)
	case contracts.ConclusionTimedOut:
		return c.say(language, clitext.SessionPRConclusionTimeout, nil)
	case contracts.ConclusionActionRequired:
		return c.say(language, clitext.SessionPRConclusionAction, nil)
	case contracts.ConclusionOther:
		return c.say(language, clitext.SessionPRConclusionOther, nil)
	}
	return c.unknownWord(language, conclusion.String())
}

func (c commands) unknownWord(language i18n.Language, value string) (string, error) {
	return c.say(language, clitext.SessionPRUnknownValue, clitext.Params{clitext.ParamValue: value})
}

func (c commands) reviewWord(language i18n.Language, review forge.AgentReviewState) (string, error) {
	return c.say(language, reviewStateKey(review), nil)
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

func (c commands) resetWord(language i18n.Language, reset time.Time) (string, error) {
	if reset.IsZero() {
		return c.say(language, clitext.SessionPRResetUnknown, nil)
	}
	return reset.UTC().Format(time.RFC3339), nil
}
