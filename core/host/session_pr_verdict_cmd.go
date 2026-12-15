package host

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

const (
	verbPRApprove        = "approve"
	verbPRRequestChanges = "request-changes"
	verbPRMerge          = "merge"
	paramConfirm         = "confirm"
)

var (
	errPRReviewUnsupported = sessionPRError{clitext.SessionPRReviewUnsupported}
	errPRHeadUnrecorded    = sessionPRError{clitext.SessionPRHeadUnrecorded}
	errPRMergeUnconfirmed  = sessionPRError{clitext.SessionPRMergeUnconfirmed}
)

type reviewTarget struct {
	prTarget

	reviewer     contracts.ForgeReviewer
	recordedHead string
}

func (p sessionPRs) approveVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRApprove).
		Help(clitext.CmdHelpSessionPRApprove).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return p.submitVerdict(ctx, input, contracts.ReviewVerdictApprove, clitext.SessionPRApproved)
		})
}

func (p sessionPRs) requestChangesVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRRequestChanges).
		Help(clitext.CmdHelpSessionPRRequestChanges).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, true).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return p.submitVerdict(ctx, input, contracts.ReviewVerdictRequestChanges, clitext.SessionPRChangesRequested)
		})
}

func (p sessionPRs) mergeVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRMerge).
		Help(clitext.CmdHelpSessionPRMerge).
		Access(nsSession, contracts.LevelAdmin).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		ValueParam(paramConfirm, clitext.CmdParamSessionPRConfirm, true).
		Do(p.merge)
}

func (p sessionPRs) submitVerdict(ctx context.Context, input contracts.Input, verdict contracts.ReviewVerdict, done clitext.Key) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	body := strings.TrimSpace(input.Get(paramBody))
	if verdict == contracts.ReviewVerdictRequestChanges && body == "" {
		return contracts.Result{}, p.blankReviewText(input.Get(paramName))
	}
	target, err := p.reviewTarget(ctx, input.Get(paramName), contracts.EffectSend, nil)
	if err != nil {
		return contracts.Result{}, err
	}
	number := target.ref.Number()
	head, err := contracts.ParseCommitSHA(target.recordedHead)
	if err != nil {
		return contracts.Result{}, p.messages.Failure(target.language, errPRHeadUnrecorded, errPRHeadUnrecorded.key, clitext.Params{clitext.ParamNumber: number})
	}
	review, err := contracts.NewReviewSubmission(target.ref, head, verdict, body)
	if err != nil {
		return contracts.Result{}, p.reviewFailure(target.language, number, head.String(), err)
	}
	if err := target.reviewer.SubmitReview(ctx, review); err != nil {
		return contracts.Result{}, p.reviewFailure(target.language, number, head.String(), err)
	}
	return cli.Data(p.messages.Text(target.language, done, clitext.Params{clitext.ParamNumber: number}))
}

func (p sessionPRs) merge(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	confirmed, err := contracts.ParseCommitSHA(strings.TrimSpace(input.Get(paramConfirm)))
	if err != nil {
		return contracts.Result{}, p.messages.Failure(namedSessionLanguage(p.store, name, p.lang()), errPRMergeUnconfirmed, errPRMergeUnconfirmed.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.reviewTarget(ctx, name, contracts.EffectAdmin, nil)
	if err != nil {
		return contracts.Result{}, err
	}
	number := target.ref.Number()
	live, err := target.forge.PullRequest(ctx, target.ref, contracts.Revision(""))
	if err != nil {
		return contracts.Result{}, p.failure(target.language, err)
	}
	if live.HeadSHA.String() != confirmed.String() {
		return contracts.Result{}, p.messages.Failure(target.language, contracts.ErrHeadMoved, clitext.SessionPRHeadChanged, clitext.Params{
			clitext.ParamNumber: number,
			clitext.ParamHead:   confirmed.String(),
			clitext.ParamLive:   escapeLine(live.HeadSHA.String()),
		})
	}
	merge, err := contracts.NewPullRequestMerge(target.ref, contracts.MergeMethodMerge, confirmed)
	if err != nil {
		return contracts.Result{}, p.reviewFailure(target.language, number, confirmed.String(), err)
	}
	if err := target.reviewer.MergeAtHead(ctx, merge); err != nil {
		return contracts.Result{}, p.reviewFailure(target.language, number, confirmed.String(), err)
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRMerged, clitext.Params{clitext.ParamNumber: number}))
}

func (p sessionPRs) blankReviewText(name string) error {
	sess, err := p.session(name)
	if err != nil {
		return err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	if sess.PullRequest == 0 {
		return p.messages.Failure(language, errSessionPRNone, errSessionPRNone.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	return p.messages.Failure(language, contracts.ErrReviewBodyRequired, clitext.SessionPRReviewBodyRequired, clitext.Params{clitext.ParamNumber: sess.PullRequest})
}

func (p sessionPRs) reviewTarget(ctx context.Context, name string, effect contracts.Effect, check reviewCheck) (reviewTarget, error) {
	sess, err := p.session(name)
	if err != nil {
		return reviewTarget{}, err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	if refusal := p.remoteRefusal(language, name, sess); refusal != nil {
		return reviewTarget{}, refusal
	}
	if sess.PullRequest == 0 {
		return reviewTarget{}, p.messages.Failure(language, errSessionPRNone, errSessionPRNone.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return reviewTarget{}, err
	}
	repo, err := p.verifiedOrigin(ctx, language, dir)
	if err != nil {
		return reviewTarget{}, err
	}
	ref, err := contracts.NewPullRequestRef(repo, sess.PullRequest)
	if err != nil {
		return reviewTarget{}, p.failure(language, err)
	}
	if check != nil {
		if checkErr := check(ref); checkErr != nil {
			return reviewTarget{}, checkErr
		}
	}
	credentials, err := p.grant(ctx, language, repo, effect)
	if err != nil {
		return reviewTarget{}, err
	}
	client, err := p.opener(ctx, repo.Host(), credentials)
	if err != nil {
		return reviewTarget{}, p.failure(language, err)
	}
	reviewer, ok := client.(contracts.ForgeReviewer)
	if !ok {
		return reviewTarget{}, p.messages.Failure(language, errPRReviewUnsupported, errPRReviewUnsupported.key, clitext.Params{clitext.ParamForge: forgeport.Name()})
	}
	return reviewTarget{
		prTarget:     prTarget{name: name, language: language, forge: client, ref: ref},
		reviewer:     reviewer,
		recordedHead: sess.PullRequestRecord().HeadSHA,
	}, nil
}

func (p sessionPRs) reviewFailure(language i18n.Language, number int, head string, err error) error {
	if errors.Is(err, contracts.ErrHeadMoved) {
		return p.messages.Failure(language, err, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: number, clitext.ParamHead: escapeLine(head)})
	}
	if errors.Is(err, contracts.ErrReviewBodyRequired) {
		return p.messages.Failure(language, err, clitext.SessionPRReviewBodyRequired, clitext.Params{clitext.ParamNumber: number})
	}
	if refused, ok := errors.AsType[*contracts.ForgeMergeRefusedError](err); ok {
		word, wordErr := p.mergeWord(language, refused.State)
		if wordErr != nil {
			return wordErr
		}
		return p.messages.Failure(language, err, clitext.SessionPRMergeRefused, clitext.Params{clitext.ParamNumber: number, clitext.ParamMerge: word})
	}
	if errors.Is(err, contracts.ErrForgeWriteRefused) {
		return p.messages.Failure(language, err, clitext.SessionPRWriteRefused, clitext.Params{clitext.ParamNumber: number})
	}
	return p.failure(language, err)
}
