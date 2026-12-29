// Package localreviewcmd declares the commands over the review of a session that no forge holds yet: it reads their arguments,
// asks the desk, and renders what it answers.
package localreviewcmd

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
)

const (
	groupComment = "comment"

	paramName    = "name"
	paramPath    = "path"
	paramLine    = "line"
	paramBody    = "body"
	paramComment = "comment"
	paramAxes    = "axes"
)

// Needs is what the commands ask of their host. Language is the one of the operator, for a caller that sends none, and
// UnknownSession phrases the refusal of a session that does not exist.
type Needs struct {
	Messages       *clitext.Messages
	Language       func() i18n.Language
	Desk           *localreview.Desk
	UnknownSession func(session string) error
}

type commands struct {
	Needs
}

// SessionCommands returns the commands that comment the lines of a session and record what it found in its own work.
func SessionCommands(needs Needs) ([]command.Command, error) {
	shared := commands{needs}
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	declared := []command.Command{
		command.Leaf(name("pre-review"), contracts.EffectSend, shared.preReview).
			SessionParam(paramName).
			Param(paramName, clitext.CmdParamSessionName, true).
			ValueParam(paramAxes, clitext.CmdParamSessionPreReviewAxes, true).
			Sessions(command.SessionAll).
			Access(authz.SessionResource).
			Role(contracts.RoleOperator).
			Stewards(command.SessionAll),
		command.Group(
			name(groupComment),
			writing(name("add"), shared.add).
				ValueParam(paramPath, clitext.CmdParamSessionCommentPath, true).
				ValueParam(paramLine, clitext.CmdParamSessionCommentLine, true).
				ValueParam(paramBody, clitext.CmdParamSessionCommentBody, true),
			command.Leaf(name("list"), contracts.EffectRead, shared.list).
				Role(contracts.RoleViewer).Sessions(command.SessionAll).
				SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true),
			writing(name("reply"), shared.reply).
				ValueParam(paramComment, clitext.CmdParamSessionCommentID, true).
				ValueParam(paramBody, clitext.CmdParamSessionCommentBody, true),
			writing(name("resolve"), shared.resolve).
				ValueParam(paramComment, clitext.CmdParamSessionCommentID, true),
		),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return declared, nil
}

func writing(name command.Name, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	return command.Leaf(name, contracts.EffectSend, run).
		SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).
		Sessions(command.SessionAll).Access(authz.SessionResource)
}

func (c commands) add(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := input.Get(paramName)
	line, err := strconv.Atoi(input.Get(paramLine))
	if err != nil {
		line = 0
	}
	comment, err := c.Desk.Comment(ctx, session, localreview.Remark{Path: input.Get(paramPath), Line: line, Body: input.Get(paramBody)})
	if err != nil {
		return contracts.Result{}, c.explain(ctx, input, err)
	}
	return c.say(ctx, clitext.SessionCommentAdded, clitext.Params{clitext.ParamID: comment, clitext.ParamName: session})
}

func (c commands) reply(ctx context.Context, input command.Input) (contracts.Result, error) {
	comment := input.Get(paramComment)
	if err := c.Desk.Reply(ctx, input.Get(paramName), comment, input.Get(paramBody)); err != nil {
		return contracts.Result{}, c.explain(ctx, input, err)
	}
	return c.say(ctx, clitext.SessionCommentReplied, clitext.Params{clitext.ParamID: comment})
}

func (c commands) resolve(ctx context.Context, input command.Input) (contracts.Result, error) {
	comment := input.Get(paramComment)
	if err := c.Desk.Resolve(ctx, input.Get(paramName), comment); err != nil {
		return contracts.Result{}, c.explain(ctx, input, err)
	}
	return c.say(ctx, clitext.SessionCommentResolved, clitext.Params{clitext.ParamID: comment})
}

type commentsView struct {
	Session  string                `json:"session"`
	Comments []localreview.Comment `json:"comments"`
}

func (c commands) list(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := input.Get(paramName)
	comments, err := c.Desk.Comments(session)
	if err != nil {
		return contracts.Result{}, c.explain(ctx, input, err)
	}
	encoded, err := json.Marshal(commentsView{Session: session, Comments: cli.Rows(comments)})
	return contracts.DataResult(string(encoded)), err
}

func (c commands) preReview(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := input.Get(paramName)
	if err := c.Desk.PreReview(ctx, session, input.Get(paramAxes)); err != nil {
		return contracts.Result{}, c.explain(ctx, input, err)
	}
	return c.say(ctx, clitext.SessionPreReviewRecorded, clitext.Params{clitext.ParamName: session})
}

func (c commands) say(ctx context.Context, key clitext.Key, params clitext.Params) (contracts.Result, error) {
	return cli.Data(c.Messages.Text(clitext.CallerLanguage(ctx, c.Language), key, clitext.Printable(params)))
}
