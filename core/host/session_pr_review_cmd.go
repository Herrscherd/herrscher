package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

const (
	verbPRReady       = "ready"
	verbPRResolve     = "resolve"
	verbPRCommentLine = "comment-line"
	paramPath         = "path"
	paramLine         = "line"
	paramSide         = "side"
	sideLeft          = "left"
	sideRight         = "right"
)

var (
	errPRReviewUnsupported = sessionPRError{clitext.SessionPRReviewUnsupported}
	errPRBadSide           = sessionPRError{clitext.SessionPRBadSide}
	errPRBadLine           = sessionPRError{clitext.SessionPRBadLine}
)

type reviewAction func(ctx context.Context, reviewer contracts.ForgeReviewer, target prTarget) error

func (p sessionPRs) readyVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRReady).
		Help(clitext.CmdHelpSessionPRReady).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		Do(p.ready)
}

func (p sessionPRs) resolveVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRResolve).
		Help(clitext.CmdHelpSessionPRResolve).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		ValueParam(paramThread, clitext.CmdParamSessionPRThread, true).
		Do(p.resolve)
}

func (p sessionPRs) commentLineVerb() contracts.Cmd {
	return contracts.New(nsSession, verbPR, verbPRCommentLine).
		Help(clitext.CmdHelpSessionPRLine).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionPRName, true).
		ValueParam(paramPath, clitext.CmdParamSessionPRPath, true).
		ValueParam(paramLine, clitext.CmdParamSessionPRLine, true).
		ValueParam(paramSide, clitext.CmdParamSessionPRSide, false).
		ValueParam(paramBody, clitext.CmdParamSessionPRLineBody, true).
		Do(p.commentLine)
}

func (p sessionPRs) ready(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.reviewWrite(ctx, input.Get(paramName), func(ctx context.Context, reviewer contracts.ForgeReviewer, target prTarget) error {
		return reviewer.MarkReadyForReview(ctx, target.ref)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRMarkedReady, clitext.Params{clitext.ParamNumber: target.ref.Number()}))
}

func (p sessionPRs) resolve(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.reviewWrite(ctx, input.Get(paramName), func(ctx context.Context, reviewer contracts.ForgeReviewer, target prTarget) error {
		thread, err := contracts.NewThreadRef(target.ref, strings.TrimSpace(input.Get(paramThread)))
		if err != nil {
			return err
		}
		return reviewer.ResolveThread(ctx, thread)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRThreadResolved, clitext.Params{clitext.ParamNumber: target.ref.Number()}))
}

func (p sessionPRs) commentLine(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	name := input.Get(paramName)
	language := namedSessionLanguage(p.store, name, p.lang())
	side, err := p.diffSide(language, input.Get(paramSide))
	if err != nil {
		return contracts.Result{}, err
	}
	line, err := p.diffLine(language, input.Get(paramLine))
	if err != nil {
		return contracts.Result{}, err
	}
	target, err := p.reviewWrite(ctx, name, func(ctx context.Context, reviewer contracts.ForgeReviewer, target prTarget) error {
		return p.postLineComment(ctx, reviewer, target, side, line, input)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRLineCommented, clitext.Params{
		clitext.ParamNumber: target.ref.Number(),
		clitext.ParamPath:   escapeLine(input.Get(paramPath)),
		clitext.ParamLine:   line,
	}))
}

func (p sessionPRs) postLineComment(ctx context.Context, reviewer contracts.ForgeReviewer, target prTarget, side contracts.DiffSide, line int, input contracts.Input) error {
	head, err := p.knownHead(target)
	if err != nil {
		return err
	}
	comment, err := contracts.NewLineComment(target.ref, head, input.Get(paramPath), line, side, input.Get(paramBody))
	if err != nil {
		return err
	}
	return reviewer.CommentOnLine(ctx, comment)
}

func (p sessionPRs) reviewWrite(ctx context.Context, name string, act reviewAction) (prTarget, error) {
	target, err := p.reviewTarget(ctx, name)
	if err != nil {
		return prTarget{}, err
	}
	reviewer, ok := target.forge.(contracts.ForgeReviewer)
	if !ok {
		return prTarget{}, p.messages.Failure(target.language, errPRReviewUnsupported, errPRReviewUnsupported.key, clitext.Params{clitext.ParamForge: forgeport.Name()})
	}
	if err := act(ctx, reviewer, target); err != nil {
		return prTarget{}, p.reviewFailure(target, err)
	}
	return target, nil
}

func (p sessionPRs) reviewFailure(target prTarget, err error) error {
	if errors.Is(err, contracts.ErrHeadMoved) {
		return p.messages.Failure(target.language, err, clitext.SessionPRHeadStale, clitext.Params{
			clitext.ParamName:   escapeLine(target.name),
			clitext.ParamNumber: target.ref.Number(),
		})
	}
	return p.failure(target.language, err)
}

func (p sessionPRs) knownHead(target prTarget) (contracts.CommitSHA, error) {
	sess, err := p.session(target.name)
	if err != nil {
		return contracts.CommitSHA{}, err
	}
	head, err := contracts.ParseCommitSHA(sess.PullRequestHeadSHA)
	if err != nil {
		return contracts.CommitSHA{}, fmt.Errorf("%w: %w", contracts.ErrHeadMoved, err)
	}
	return head, nil
}

func (p sessionPRs) diffSide(language i18n.Language, raw string) (contracts.DiffSide, error) {
	switch raw {
	case "", sideRight:
		return contracts.DiffSideRight, nil
	case sideLeft:
		return contracts.DiffSideLeft, nil
	}
	return 0, p.messages.Failure(language, errPRBadSide, errPRBadSide.key, clitext.Params{clitext.ParamValue: escapeLine(raw)})
}

func (p sessionPRs) diffLine(language i18n.Language, raw string) (int, error) {
	line, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || line < 1 {
		return 0, p.messages.Failure(language, errPRBadLine, errPRBadLine.key, clitext.Params{clitext.ParamValue: escapeLine(raw)})
	}
	return line, nil
}

func (p sessionPRs) reviewTarget(ctx context.Context, name string) (prTarget, error) {
	sess, err := p.session(name)
	if err != nil {
		return prTarget{}, err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	if refusal := p.remoteRefusal(language, name, sess); refusal != nil {
		return prTarget{}, refusal
	}
	if sess.PullRequest == 0 {
		return prTarget{}, p.messages.Failure(language, errSessionPRNone, errSessionPRNone.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return prTarget{}, err
	}
	repo, credentials, err := p.grantVerifiedOrigin(ctx, language, dir, contracts.EffectWrite)
	if err != nil {
		return prTarget{}, err
	}
	ref, err := contracts.NewPullRequestRef(repo, sess.PullRequest)
	if err != nil {
		return prTarget{}, p.failure(language, err)
	}
	client, err := p.opener(ctx, repo.Host(), credentials)
	if err != nil {
		return prTarget{}, p.failure(language, err)
	}
	return prTarget{name: name, language: language, forge: client, ref: ref}, nil
}
