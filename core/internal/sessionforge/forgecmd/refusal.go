package forgecmd

import (
	"context"
	"errors"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

type refusal struct {
	err      error
	facts    sessionforge.Facts
	language i18n.Language
}

type phrase struct {
	matches func(refusal) bool
	key     clitext.Key
	params  func(commands, refusal) (clitext.Params, error)
	cause   func(refusal) error
}

type lineError struct {
	err error
}

func (e lineError) Error() string { return termpaint.Escape(e.err.Error()).String() }

func (e lineError) Phrase(messages *clitext.Messages, language i18n.Language) string {
	text, _ := messages.ErrorText(i18n.Resolve(language), e.err)
	return termpaint.Escape(text).String()
}

func (e lineError) Unwrap() error { return e.err }

type detailError string

func (e detailError) Error() string { return string(e) }

func (c commands) explain(language i18n.Language, err error) error {
	if unclosed, found := errors.AsType[*unclosedError](err); found {
		return unclosed.cause
	}
	if unknown, found := errors.AsType[*sessionforge.UnknownSessionError](err); found {
		return c.UnknownSession(unknown.Session)
	}
	refused := refusal{err: err, language: language}
	if carried, found := errors.AsType[*sessionforge.RefusalError](err); found {
		refused.facts = carried.Facts
	}
	for _, known := range append(deskPhrases(), forgePhrases()...) {
		if known.matches(refused) {
			return c.phrased(refused, known)
		}
	}
	if found, known := c.Messages.RefusalFailure(language, err); found {
		return c.Messages.CausedFailure(language, known, clitext.SessionPRFailed, nil)
	}
	return c.Messages.CausedFailure(language, lineError{err}, clitext.SessionPRFailed, nil)
}

func (c commands) phrased(refused refusal, chosen phrase) error {
	var params clitext.Params
	if chosen.params != nil {
		read, err := chosen.params(c, refused)
		if err != nil {
			return err
		}
		params = clitext.Printable(read)
	}
	if chosen.cause != nil {
		return c.Messages.CausedFailure(refused.language, lineError{chosen.cause(refused)}, chosen.key, params)
	}
	return c.Messages.Failure(refused.language, refused.err, chosen.key, params)
}

func deskPhrases() []phrase {
	return []phrase{
		{matches: is(sessionforge.ErrSlowForge), key: clitext.SessionPRTimedOutLater},
		{matches: is(sessionforge.ErrRemote), key: clitext.SessionPRRemote, params: name},
		{matches: is(sessionforge.ErrNoPullRequest), key: clitext.SessionPRNone, params: name},
		{matches: is(sessionforge.ErrNoDir), key: clitext.SessionPRNoDir, params: name},
		{matches: is(forge.ErrPullRequestOpening), key: clitext.SessionPROpening, params: name},
		{matches: is(forge.ErrPullRequestRecorded), key: clitext.SessionPRRecorded, params: nameAndNumber},
		{matches: is(sessionforge.ErrBranchUnpushed), key: clitext.SessionPRUnpushed, params: branch},
		{matches: is(sessionforge.ErrOpenedUnrecorded), key: clitext.SessionPROpenedUnrecorded, params: opened, cause: detail},
		{matches: is(sessionforge.ErrReviewUnsupported), key: clitext.SessionPRReviewUnsupported, params: forgeName},
		{matches: is(sessionforge.ErrCommitsUnsupported), key: clitext.SessionPRCommitsUnsupported},
		{matches: is(sessionforge.ErrHeadUnrecorded), key: clitext.SessionPRHeadUnrecorded, params: number},
		{matches: is(sessionforge.ErrMergeUnconfirmed), key: clitext.SessionPRMergeUnconfirmed, params: name},
		{matches: is(sessionforge.ErrHeadChanged), key: clitext.SessionPRHeadChanged, params: changedHead},
		{matches: is(sessionforge.ErrReviewEnded), key: clitext.SessionPRReviewEnded, params: endedState},
		{matches: is(sessionforge.ErrReviewRunning), key: clitext.SessionPRReviewRunning, params: numberAndHead},
		{matches: is(sessionforge.ErrUnknownAgent), key: clitext.SessionPRReviewAgentUnknown, params: agentName},
		{matches: is(sessionforge.ErrNoCoordinator), key: clitext.HostFaultCoordinationNoCoordinator},
		{matches: is(sessionforge.ErrNotReviewer), key: clitext.SessionPRVerdictNotReviewer, params: name},
		{matches: is(sessionforge.ErrNoReview), key: clitext.SessionPRVerdictNoReview, params: name},
		{matches: beforePullRequest(sessionforge.ErrReviewFailed), key: clitext.SessionPRVerdictFailedBeforePR},
		{matches: beforePullRequest(sessionforge.ErrReviewDecided), key: clitext.SessionPRVerdictDecidedBeforePR},
		{matches: is(sessionforge.ErrReviewFailed), key: clitext.SessionPRVerdictFailed, params: number},
		{matches: is(sessionforge.ErrReviewDecided), key: clitext.SessionPRVerdictDecided, params: number},
		{matches: is(sessionforge.ErrReviewAwaited), key: clitext.SessionPRAwaitingReview, params: nameAndSession},
		{matches: is(sessionforge.ErrReviewHead), key: clitext.SessionPRVerdictHeadMismatch, params: reviewedHead},
		{matches: is(sessionforge.ErrVerdictUnknown), key: clitext.SessionPRVerdictUnknown, params: value},
		{matches: is(forge.ErrAxisUnknown), key: clitext.SessionPRAxisUnknown, params: value},
		{matches: is(forge.ErrAxisInvalid), key: clitext.SessionPRAxisInvalid, params: value},
		{matches: is(sessionforge.ErrSummaryNeeded), key: clitext.SessionPRVerdictSummaryNeeded},
		{matches: is(sessionforge.ErrSummaryLong), key: clitext.SessionPRVerdictSummaryLong, params: summaryLimit},
		{matches: is(sessionforge.ErrNothingToEnd), key: clitext.SessionEndNoPR, params: name},
		{matches: is(sessionforge.ErrStillOpen), key: clitext.SessionEndOpen, params: nameAndNumber},
		{matches: is(sessionforge.ErrDetached), key: clitext.SessionEndDetached, params: name},
		{matches: is(sessionforge.ErrUncommitted), key: clitext.SessionEndDirty, params: name},
		{matches: is(sessionforge.ErrCommitsUnpushed), key: clitext.SessionEndUnpushed, params: branch},
		{matches: is(sessionforge.ErrFileOutside), key: clitext.SessionPRFileOutside, params: path},
		{matches: is(sessionforge.ErrFileMissing), key: clitext.SessionPRFileMissing, params: path},
		{matches: is(sessionforge.ErrFileDirectory), key: clitext.SessionPRFileDirectory, params: path},
		{matches: is(sessionforge.ErrFileNotRegular), key: clitext.SessionPRFileNotRegular, params: path},
		{matches: is(sessionforge.ErrLinePastEnd), key: clitext.SessionPRFileLinePastEnd, params: pathAndLine},
		{matches: is(sessionforge.ErrNoIssueWriter), key: clitext.SessionIssueNoWriter},
		{matches: is(sessionforge.ErrIssueNumber), key: clitext.SessionIssueBadNumber, params: rawNumber},
		{matches: is(sessionforge.ErrIssueState), key: clitext.SessionIssueBadState, params: issueState},
		{matches: is(sessionforge.ErrIssueLimit), key: clitext.SessionIssueBadLimit, params: issueLimit},
		{matches: is(sessionforge.ErrIssueNotFound), key: clitext.SessionIssueNotFound, params: issueOfRepository},
		{matches: is(sessionforge.ErrPullsUnsupported), key: clitext.ForgePullsUnsupported, params: forgeAsName},
	}
}

func forgePhrases() []phrase {
	return []phrase{
		{matches: is(sessionforge.ErrReplyRefused), key: clitext.SessionPRReplyNotRecorded},
		{matches: is(context.DeadlineExceeded), key: clitext.SessionPRTimedOut},
		{matches: is(contractsforge.ErrNotConnected), key: clitext.SessionPRNotConnected, params: forgeName},
		{matches: is(contractsforge.ErrUnauthorized), key: clitext.SessionPRUnauthorized, params: forgeName},
		{matches: is(contractsforge.ErrForbidden), key: clitext.SessionPRForbidden},
		{matches: is(contractsforge.ErrNotFound), key: clitext.SessionPRForgeNotFound},
		{matches: as[*contractsforge.RateLimitedError](), key: clitext.SessionPRRateLimited, params: rateReset},
		{matches: is(contractsforge.ErrWrongHost), key: clitext.SessionPRWrongHost, params: forgeHost},
		{matches: is(forgeport.ErrNoPlugin), key: clitext.SessionPRForgeMissing},
		{matches: is(forge.ErrTooManyPages), key: clitext.SessionPRPagesExceeded, params: pages},
		{matches: is(sessionforge.ErrNoBase), key: clitext.SessionPRNoBase},
		{matches: is(sessionforge.ErrNoOrigin), key: clitext.SessionPRNoOrigin, params: originPath},
		{matches: is(contractsforge.ErrInvalidRepoRef), key: clitext.SessionPROriginInvalid},
		{matches: as[*sessionforge.OriginError](), key: clitext.SessionPROriginRead, params: originPath, cause: originReason},
		{matches: is(sessionforge.ErrRepositoryRefused), key: clitext.SessionPRRepositoryRefused},
		{matches: as[gitenv.RemoteRedirectionError](), key: clitext.SessionPRRedirected},
		{matches: is(forge.ErrPullRequestMismatch), key: clitext.SessionPRRecordMismatch},
		{matches: is(contractsforge.ErrEmptyComment), key: clitext.SessionPRCommentEmpty},
		{matches: is(contractsforge.ErrInvalidRef), key: clitext.SessionPRRefInvalid},
		{matches: is(contractsforge.ErrInvalidDiffPath), key: clitext.SessionPRDiffPathInvalid, params: value},
		{matches: is(contractsforge.ErrInvalidDiffLine), key: clitext.SessionPRDiffLineInvalid, params: value},
		{matches: is(contractsforge.ErrInvalidDiffSide), key: clitext.SessionPRDiffSideInvalid, params: value},
		{matches: numbered(is(contractsforge.ErrHeadMoved)), key: clitext.SessionPRHeadMoved, params: numberAndHead},
		{matches: numbered(is(contractsforge.ErrReviewBodyRequired)), key: clitext.SessionPRReviewBodyRequired, params: number},
		{matches: numbered(as[*contractsforge.MergeRefusedError]()), key: clitext.SessionPRMergeRefused, params: refusedMerge},
		{matches: numbered(is(contractsforge.ErrWriteRefused)), key: clitext.SessionPRWriteRefused, params: number},
		{matches: as[checkout.HostKeyUnconfirmedError](), key: clitext.SessionPRFailed, cause: gitReason},
		{matches: gitSpoke, key: clitext.SessionPRGitFailed, cause: gitReason},
		{matches: as[checkout.FailedError](), key: clitext.SessionPRGitExited, params: gitCode},
	}
}

func is(target error) func(refusal) bool {
	return func(refused refusal) bool { return errors.Is(refused.err, target) }
}

func beforePullRequest(target error) func(refusal) bool {
	return func(refused refusal) bool { return is(target)(refused) && refused.facts.Number == 0 }
}

func as[kind error]() func(refusal) bool {
	return func(refused refusal) bool {
		_, ok := errors.AsType[kind](refused.err)
		return ok
	}
}

func numbered(matches func(refusal) bool) func(refusal) bool {
	return func(refused refusal) bool { return refused.facts.Number > 0 && matches(refused) }
}

func gitSpoke(refused refusal) bool {
	return checkout.Reason(refused.err) != nil
}
