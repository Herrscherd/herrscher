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

type lineComment struct {
	path string
	line int
	side contracts.DiffSide
	body string
}

type reviewAction func(ctx context.Context, reviewer contracts.ForgeReviewer, target reviewTarget) error

type reviewCheck func(ref contracts.PullRequestRef) error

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
	target, err := p.reviewWrite(ctx, input.Get(paramName), "", nil, func(ctx context.Context, reviewer contracts.ForgeReviewer, target reviewTarget) error {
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
	name := input.Get(paramName)
	language := namedSessionLanguage(p.store, name, p.lang())
	threadID := strings.TrimSpace(input.Get(paramThread))
	if threadID == "" {
		return contracts.Result{}, p.inputFailure(language, contracts.ErrInvalidRef, "")
	}
	target, err := p.reviewWrite(ctx, name, "", nil, func(ctx context.Context, reviewer contracts.ForgeReviewer, target reviewTarget) error {
		thread, err := contracts.NewThreadRef(target.ref, threadID)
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
	draft, err := p.lineCommentInput(language, input)
	if err != nil {
		return contracts.Result{}, err
	}
	sess, err := p.session(name)
	if err != nil {
		return contracts.Result{}, err
	}
	if sess.PullRequest == 0 {
		return contracts.Result{}, p.messages.Failure(language, errSessionPRNone, errSessionPRNone.key, clitext.Params{clitext.ParamName: escapeLine(name)})
	}
	head, err := contracts.ParseCommitSHA(sess.PullRequestHeadSHA)
	if err != nil {
		return contracts.Result{}, p.messages.Failure(language, errPRHeadUnrecorded, errPRHeadUnrecorded.key, clitext.Params{clitext.ParamNumber: sess.PullRequest})
	}
	var review contracts.LineComment
	target, err := p.reviewWrite(ctx, name, head.String(), func(ref contracts.PullRequestRef) error {
		built, buildErr := contracts.NewLineComment(ref, head, draft.path, draft.line, draft.side, draft.body)
		if buildErr != nil {
			return p.lineRefusal(language, buildErr, draft)
		}
		review = built
		return nil
	}, func(ctx context.Context, reviewer contracts.ForgeReviewer, target reviewTarget) error {
		return reviewer.CommentOnLine(ctx, review)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(p.messages.Text(target.language, clitext.SessionPRLineCommented, clitext.Params{
		clitext.ParamNumber: target.ref.Number(),
		clitext.ParamPath:   escapeLine(draft.path),
		clitext.ParamLine:   draft.line,
	}))
}

func (p sessionPRs) reviewWrite(ctx context.Context, name, head string, check reviewCheck, act reviewAction) (reviewTarget, error) {
	target, err := p.reviewTarget(ctx, name, contracts.EffectWrite, check)
	if err != nil {
		return reviewTarget{}, err
	}
	if err := act(ctx, target.reviewer, target); err != nil {
		return reviewTarget{}, p.reviewFailure(target.language, target.ref.Number(), head, err)
	}
	return target, nil
}

func (p sessionPRs) lineCommentInput(language i18n.Language, input contracts.Input) (lineComment, error) {
	rawSide := input.Get(paramSide)
	side, err := diffSide(rawSide)
	if err != nil {
		return lineComment{}, p.inputFailure(language, err, rawSide)
	}
	rawLine := input.Get(paramLine)
	line, err := diffLine(rawLine)
	if err != nil {
		return lineComment{}, p.inputFailure(language, err, rawLine)
	}
	return lineComment{path: input.Get(paramPath), line: line, side: side, body: strings.TrimSpace(input.Get(paramBody))}, nil
}

func (p sessionPRs) lineRefusal(language i18n.Language, err error, comment lineComment) error {
	switch {
	case errors.Is(err, contracts.ErrInvalidDiffPath):
		return p.inputFailure(language, err, comment.path)
	case errors.Is(err, contracts.ErrInvalidDiffLine):
		return p.inputFailure(language, err, strconv.Itoa(comment.line))
	}
	return p.inputFailure(language, err, "")
}

func (p sessionPRs) inputFailure(language i18n.Language, err error, value string) error {
	switch {
	case errors.Is(err, contracts.ErrEmptyComment):
		return p.messages.Failure(language, err, clitext.SessionPRCommentEmpty, nil)
	case errors.Is(err, contracts.ErrInvalidDiffPath):
		return p.messages.Failure(language, err, clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: escapeLine(value)})
	case errors.Is(err, contracts.ErrInvalidDiffLine):
		return p.messages.Failure(language, err, clitext.SessionPRDiffLineInvalid, clitext.Params{clitext.ParamValue: escapeLine(value)})
	case errors.Is(err, contracts.ErrInvalidDiffSide):
		return p.messages.Failure(language, err, clitext.SessionPRDiffSideInvalid, clitext.Params{clitext.ParamValue: escapeLine(value)})
	case errors.Is(err, contracts.ErrInvalidRef):
		return p.messages.Failure(language, err, clitext.SessionPRRefInvalid, nil)
	}
	return p.failure(language, err)
}

func diffSide(raw string) (contracts.DiffSide, error) {
	switch raw {
	case "", sideRight:
		return contracts.DiffSideRight, nil
	case sideLeft:
		return contracts.DiffSideLeft, nil
	}
	return 0, fmt.Errorf("%q: %w", raw, contracts.ErrInvalidDiffSide)
}

func diffLine(raw string) (int, error) {
	line, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%q: %w", raw, contracts.ErrInvalidDiffLine)
	}
	return line, nil
}
