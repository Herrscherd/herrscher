package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type prFacts struct {
	number int
	head   string
	value  string
}

type prFault struct {
	matches func(error, prFacts) bool
	key     clitext.Key
	params  func(sessionPRs, i18n.Language, error, prFacts) (clitext.Params, error)
	cause   func(error) error
}

func (p sessionPRs) faultError(language i18n.Language, err error, facts prFacts) error {
	for _, fault := range sessionPRFaults() {
		if !fault.matches(err, facts) {
			continue
		}
		params, paramsErr := fault.params(p, language, err, facts)
		if paramsErr != nil {
			return paramsErr
		}
		if fault.cause != nil {
			return p.messages.CausedFailure(language, fault.cause(err), fault.key, params)
		}
		return p.messages.Failure(language, err, fault.key, params)
	}
	if found, refusal := p.messages.RefusalFailure(language, err); found {
		return p.messages.CausedFailure(language, refusal, clitext.SessionPRFailed, nil)
	}
	return p.messages.CausedFailure(language, lineError{err}, clitext.SessionPRFailed, nil)
}

func (p sessionPRs) retryOnDeadline(ctx context.Context, name string, err error) error {
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	return p.messages.Failure(namedSessionLanguage(p.store, name, p.lang()), err, clitext.SessionPRTimedOutLater, nil)
}

func whenErr(target error) func(error, prFacts) bool {
	return func(err error, _ prFacts) bool {
		return errors.Is(err, target)
	}
}

func whenType[kind error]() func(error, prFacts) bool {
	return func(err error, _ prFacts) bool {
		_, ok := errors.AsType[kind](err)
		return ok
	}
}

func whenNumbered(matches func(error, prFacts) bool) func(error, prFacts) bool {
	return func(err error, facts prFacts) bool {
		return facts.number > 0 && matches(err, facts)
	}
}

func noParams(sessionPRs, i18n.Language, error, prFacts) (clitext.Params, error) {
	return clitext.Params{}, nil
}

func forgeParams(sessionPRs, i18n.Language, error, prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamForge: forgeport.Name()}, nil
}

func numberParams(_ sessionPRs, _ i18n.Language, _ error, facts prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: facts.number}, nil
}

func headParams(_ sessionPRs, _ i18n.Language, _ error, facts prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: facts.number, clitext.ParamHead: escapeLine(facts.head)}, nil
}

func valueParams(_ sessionPRs, _ i18n.Language, _ error, facts prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamValue: escapeLine(facts.value)}, nil
}

func mergeRefusedParams(prs sessionPRs, language i18n.Language, err error, facts prFacts) (clitext.Params, error) {
	refused, _ := errors.AsType[*contracts.ForgeMergeRefusedError](err)
	word, wordErr := prs.mergeWord(language, refused.State)
	if wordErr != nil {
		return nil, wordErr
	}
	return clitext.Params{clitext.ParamNumber: facts.number, clitext.ParamMerge: word}, nil
}

func rateLimitedParams(_ sessionPRs, _ i18n.Language, err error, _ prFacts) (clitext.Params, error) {
	limited, _ := errors.AsType[*contracts.ForgeRateLimitedError](err)
	return clitext.Params{clitext.ParamReset: resetText(limited.Reset)}, nil
}

func wrongHostParams(sessionPRs, i18n.Language, error, prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamHost: forgeport.DefaultHost()}, nil
}

func pagesParams(sessionPRs, i18n.Language, error, prFacts) (clitext.Params, error) {
	return clitext.Params{clitext.ParamPages: forge.MaxPages}, nil
}

func originPathParams(_ sessionPRs, _ i18n.Language, err error, _ prFacts) (clitext.Params, error) {
	origin, _ := errors.AsType[prOriginError](err)
	return clitext.Params{clitext.ParamPath: escapeLine(origin.dir)}, nil
}

func originCause(err error) error {
	origin, _ := errors.AsType[prOriginError](err)
	return lineError{plainTextError(origin.reason())}
}

func isNoOrigin(err error, _ prFacts) bool {
	origin, ok := errors.AsType[prOriginError](err)
	return ok && errors.Is(origin.cause, errPRNoOrigin)
}

func isOriginRead(err error, _ prFacts) bool {
	_, ok := errors.AsType[prOriginError](err)
	return ok
}

type plainTextError string

func (c plainTextError) Error() string { return string(c) }

func isGitFailedWithOutput(err error, _ prFacts) bool {
	failed, ok := errors.AsType[checkout.FailedError](err)
	return ok && failed.Output != ""
}

func gitFailedOutputCause(err error) error {
	failed, _ := errors.AsType[checkout.FailedError](err)
	return lineError{plainTextError(failed.Output)}
}

func gitExitedParams(_ sessionPRs, _ i18n.Language, err error, _ prFacts) (clitext.Params, error) {
	failed, _ := errors.AsType[checkout.FailedError](err)
	return clitext.Params{clitext.ParamCode: failed.Code}, nil
}

func deadlineExceeded(err error, _ prFacts) bool {
	return errors.Is(err, context.DeadlineExceeded)
}

func sessionPRFaults() []prFault {
	return []prFault{
		{matches: whenErr(errPRReplyRefused), key: errPRReplyRefused.key, params: noParams},
		{matches: deadlineExceeded, key: clitext.SessionPRTimedOut, params: noParams},
		{matches: whenErr(contracts.ErrForgeNotConnected), key: clitext.SessionPRNotConnected, params: forgeParams},
		{matches: whenErr(contracts.ErrForgeUnauthorized), key: clitext.SessionPRUnauthorized, params: forgeParams},
		{matches: whenErr(contracts.ErrForgeForbidden), key: clitext.SessionPRForbidden, params: noParams},
		{matches: whenErr(contracts.ErrForgeNotFound), key: clitext.SessionPRForgeNotFound, params: noParams},
		{matches: whenType[*contracts.ForgeRateLimitedError](), key: clitext.SessionPRRateLimited, params: rateLimitedParams},
		{matches: whenErr(contracts.ErrForgeWrongHost), key: clitext.SessionPRWrongHost, params: wrongHostParams},
		{matches: whenErr(forgeport.ErrNoPlugin), key: clitext.SessionPRForgeMissing, params: noParams},
		{matches: whenErr(forge.ErrTooManyPages), key: clitext.SessionPRPagesExceeded, params: pagesParams},
		{matches: whenErr(errPRNoBase), key: errPRNoBase.key, params: noParams},
		{matches: isNoOrigin, key: clitext.SessionPRNoOrigin, params: originPathParams},
		{matches: whenErr(contracts.ErrInvalidRepoRef), key: clitext.SessionPROriginInvalid, params: noParams},
		{matches: isOriginRead, key: clitext.SessionPROriginRead, params: originPathParams, cause: originCause},
		{matches: whenErr(connectors.ErrRepositoryRefused), key: clitext.SessionPRRepositoryRefused, params: noParams},
		{matches: whenType[gitenv.RemoteRedirectionError](), key: clitext.SessionPRRedirected, params: noParams},
		{matches: whenErr(state.ErrPullRequestMismatch), key: clitext.SessionPRRecordMismatch, params: noParams},
		{matches: whenErr(contracts.ErrEmptyComment), key: clitext.SessionPRCommentEmpty, params: noParams},
		{matches: whenErr(contracts.ErrInvalidRef), key: clitext.SessionPRRefInvalid, params: noParams},
		{matches: whenErr(contracts.ErrInvalidDiffPath), key: clitext.SessionPRDiffPathInvalid, params: valueParams},
		{matches: whenErr(contracts.ErrInvalidDiffLine), key: clitext.SessionPRDiffLineInvalid, params: valueParams},
		{matches: whenErr(contracts.ErrInvalidDiffSide), key: clitext.SessionPRDiffSideInvalid, params: valueParams},
		{matches: whenNumbered(whenErr(contracts.ErrHeadMoved)), key: clitext.SessionPRHeadMoved, params: headParams},
		{matches: whenNumbered(whenErr(contracts.ErrReviewBodyRequired)), key: clitext.SessionPRReviewBodyRequired, params: numberParams},
		{matches: whenNumbered(whenType[*contracts.ForgeMergeRefusedError]()), key: clitext.SessionPRMergeRefused, params: mergeRefusedParams},
		{matches: whenNumbered(whenErr(contracts.ErrForgeWriteRefused)), key: clitext.SessionPRWriteRefused, params: numberParams},
		{matches: isGitFailedWithOutput, key: clitext.SessionPRGitFailed, params: noParams, cause: gitFailedOutputCause},
		{matches: whenType[checkout.FailedError](), key: clitext.SessionPRGitExited, params: gitExitedParams},
	}
}
