package forgecmd

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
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

func (c commands) mergeWord(language i18n.Language, merge contractsforge.MergeState) (string, error) {
	switch merge {
	case contractsforge.MergeStateUnknown:
		return c.say(language, clitext.SessionPRMergeUnknown, nil)
	case contractsforge.MergeStateClean:
		return c.say(language, clitext.SessionPRMergeClean, nil)
	case contractsforge.MergeStateConflicting:
		return c.say(language, clitext.SessionPRMergeConflicting, nil)
	case contractsforge.MergeStateBlocked:
		return c.say(language, clitext.SessionPRMergeBlocked, nil)
	case contractsforge.MergeStateBehind:
		return c.say(language, clitext.SessionPRMergeBehind, nil)
	case contractsforge.MergeStateDraft:
		return c.say(language, clitext.SessionPRStateDraft, nil)
	}
	return c.unknownWord(language, merge.String())
}

func (c commands) checkWord(language i18n.Language, check contractsforge.Check) (string, error) {
	if conclusion, done := check.Concluded(); done {
		return c.conclusionWord(language, conclusion)
	}
	switch check.Status {
	case contractsforge.CheckQueued:
		return c.say(language, clitext.SessionPRCheckQueued, nil)
	case contractsforge.CheckInProgress:
		return c.say(language, clitext.SessionPRCheckInProgress, nil)
	case contractsforge.CheckCompleted:
		return c.say(language, clitext.SessionPRCheckCompleted, nil)
	}
	return c.unknownWord(language, check.Status.String())
}

func (c commands) conclusionWord(language i18n.Language, conclusion contractsforge.CheckConclusion) (string, error) {
	switch conclusion {
	case contractsforge.ConclusionNone:
		return c.say(language, clitext.SessionPRConclusionNone, nil)
	case contractsforge.ConclusionSuccess:
		return c.say(language, clitext.SessionPRConclusionSuccess, nil)
	case contractsforge.ConclusionFailure:
		return c.say(language, clitext.SessionPRConclusionFailure, nil)
	case contractsforge.ConclusionNeutral:
		return c.say(language, clitext.SessionPRConclusionNeutral, nil)
	case contractsforge.ConclusionCancelled:
		return c.say(language, clitext.SessionPRConclusionCancel, nil)
	case contractsforge.ConclusionSkipped:
		return c.say(language, clitext.SessionPRConclusionSkipped, nil)
	case contractsforge.ConclusionTimedOut:
		return c.say(language, clitext.SessionPRConclusionTimeout, nil)
	case contractsforge.ConclusionActionRequired:
		return c.say(language, clitext.SessionPRConclusionAction, nil)
	case contractsforge.ConclusionOther:
		return c.say(language, clitext.SessionPRConclusionOther, nil)
	}
	return c.unknownWord(language, conclusion.String())
}

func (c commands) unknownWord(language i18n.Language, value string) (string, error) {
	return c.say(language, clitext.SessionPRUnknownValue, clitext.Params{clitext.ParamValue: value})
}

func (c commands) reviewWord(language i18n.Language, review forge.AgentReviewState) (string, error) {
	switch review {
	case forge.AgentReviewApproved:
		return c.say(language, clitext.SessionPRReviewStateApproved, nil)
	case forge.AgentReviewChanges:
		return c.say(language, clitext.SessionPRReviewStateChanges, nil)
	case forge.AgentReviewFailed:
		return c.say(language, clitext.SessionPRReviewStateFailed, nil)
	case forge.AgentReviewRunning:
		return c.say(language, clitext.SessionPRReviewStateRunning, nil)
	}
	return c.unknownWord(language, review.String())
}

func (c commands) resetWord(language i18n.Language, reset time.Time) (string, error) {
	if reset.IsZero() {
		return c.say(language, clitext.SessionPRResetUnknown, nil)
	}
	return reset.UTC().Format(time.RFC3339), nil
}
