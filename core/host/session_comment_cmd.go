package host

import (
	"context"
	"errors"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	groupComment       = "comment"
	verbCommentAdd     = "add"
	verbCommentList    = "list"
	verbCommentReply   = "reply"
	verbCommentResolve = "resolve"
	paramLinePath      = "path"
	paramLineNo        = "line"
	paramLineBody      = "body"
	paramCommentID     = "comment"
)

var errSessionCommentOther = sessionRefusalError{clitext.SessionCommentOtherAgent}

type commentWrite func(ctx context.Context, input contracts.Input, sess state.Session, author state.LineAuthor) (contracts.Result, error)

func sessionCommentGroup(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.Command {
	return contracts.Group(
		name(groupComment),
		sessionCommentAddVerb(name(verbCommentAdd), messages, lang, store),
		sessionCommentListVerb(name(verbCommentList), store),
		sessionCommentReplyVerb(name(verbCommentReply), messages, lang, store),
		sessionCommentResolveVerb(name(verbCommentResolve), messages, lang, store),
	)
}

func sessionCommentAddVerb(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return sessionCommentWriteVerb(name, messages, lang, store, func(ctx context.Context, input contracts.Input, sess state.Session, author state.LineAuthor) (contracts.Result, error) {
		line, err := strconv.Atoi(input.Get(paramLineNo))
		if err != nil {
			return contracts.Result{}, state.ErrLineCommentLine
		}
		comment, err := store.AddLineComment(sess.Name, author, input.Get(paramLinePath), line, input.Get(paramLineBody), time.Now())
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(messages.Text(clitext.CallerLanguage(ctx, lang), clitext.SessionCommentAdded, clitext.Printable(clitext.Params{clitext.ParamID: comment.ID, clitext.ParamName: sess.Name})))
	}).
		ValueParam(paramLinePath, clitext.CmdParamSessionCommentPath, true).
		ValueParam(paramLineNo, clitext.CmdParamSessionCommentLine, true).
		ValueParam(paramLineBody, clitext.CmdParamSessionCommentBody, true)
}

func sessionCommentReplyVerb(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return sessionCommentWriteVerb(name, messages, lang, store, func(ctx context.Context, input contracts.Input, sess state.Session, author state.LineAuthor) (contracts.Result, error) {
		commentID := input.Get(paramCommentID)
		if _, err := store.ReplyLineComment(sess.Name, commentID, author, input.Get(paramLineBody), time.Now()); err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(messages.Text(clitext.CallerLanguage(ctx, lang), clitext.SessionCommentReplied, clitext.Printable(clitext.Params{clitext.ParamID: commentID})))
	}).
		ValueParam(paramCommentID, clitext.CmdParamSessionCommentID, true).
		ValueParam(paramLineBody, clitext.CmdParamSessionCommentBody, true)
}

func sessionCommentResolveVerb(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return sessionCommentWriteVerb(name, messages, lang, store, func(ctx context.Context, input contracts.Input, sess state.Session, author state.LineAuthor) (contracts.Result, error) {
		commentID := input.Get(paramCommentID)
		if _, err := store.ResolveLineComment(sess.Name, commentID, author); err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(messages.Text(clitext.CallerLanguage(ctx, lang), clitext.SessionCommentResolved, clitext.Printable(clitext.Params{clitext.ParamID: commentID})))
	}).ValueParam(paramCommentID, clitext.CmdParamSessionCommentID, true)
}

func sessionCommentWriteVerb(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, write commentWrite) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		target := input.Get(paramName)
		sess, ok := store.FindSession(target)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: target}
		}
		language := clitext.CallerLanguage(ctx, lang)
		params := clitext.Printable(clitext.Params{clitext.ParamName: target, clitext.ParamPath: input.Get(paramLinePath), clitext.ParamID: input.Get(paramCommentID)})
		author, err := lineAuthorFor(ctx, sess)
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, language, params, err, sessionCommentFailures())
		}
		result, err := write(ctx, input, sess, author)
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, language, withBound(params, err), err, sessionCommentFailures())
		}
		return result, nil
	}).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).Sessions(contracts.SessionAll).Access(authz.SessionResource)
}

func sessionCommentListVerb(name contracts.Name, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		target := input.Get(paramName)
		sess, ok := store.FindSession(target)
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: target}
		}
		comments := sess.LineComments
		if comments == nil {
			comments = []state.LineComment{}
		}
		return marshalChanges(sessionCommentsView{Session: target, Comments: comments})
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

type sessionCommentsView struct {
	Session  string              `json:"session"`
	Comments []state.LineComment `json:"comments"`
}

func sessionCommentFailures() []failureCause {
	return []failureCause{
		{errSessionCommentOther, clitext.SessionCommentOtherAgent},
		{state.ErrLineCommentPath, clitext.SessionCommentPath},
		{state.ErrLineCommentLine, clitext.SessionCommentLine},
		{state.ErrLineCommentEmpty, clitext.SessionCommentEmpty},
		{state.ErrLineCommentBody, clitext.SessionCommentBody},
		{state.ErrLineCommentLimit, clitext.SessionCommentLimit},
		{state.ErrLineCommentMissing, clitext.SessionCommentMissing},
		{state.ErrLineCommentPerson, clitext.SessionCommentPerson},
	}
}

func withBound(params clitext.Params, err error) clitext.Params {
	switch {
	case errors.Is(err, state.ErrLineCommentLimit):
		params[clitext.ParamMax] = strconv.Itoa(state.MaxLineMessages)
	case errors.Is(err, state.ErrLineCommentBody):
		params[clitext.ParamMax] = strconv.Itoa(state.MaxLineCommentBytes)
	}
	return params
}

func lineAuthorFor(ctx context.Context, sess state.Session) (state.LineAuthor, error) {
	caller := authz.PrincipalFrom(ctx)
	if caller.Session == "" {
		return state.LineAuthor{Name: personIDOf(caller)}, nil
	}
	if caller.Session != sess.Name {
		return state.LineAuthor{}, errSessionCommentOther
	}
	return state.LineAuthor{Name: agentNameOf(sess), Agent: true}, nil
}

func personIDOf(caller authz.Principal) string {
	if caller.ID != "" {
		return caller.ID
	}
	return authz.LocalPersonID
}

func agentNameOf(sess state.Session) string {
	if sess.Agent != "" {
		return sess.Agent
	}
	return sess.Name
}
