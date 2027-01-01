// Package movecmd declares the command that moves a session to another host: it reads its arguments, asks the mover, and
// renders what it answers.
package movecmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramName  = "name"
	paramHost  = "host"
	paramWait  = "wait"
	paramCheck = "check"
)

var (
	errNoName = localized.NewSentinel(clitext.HostFaultMoveNoName, "name the session to move with --name")
	errNoHost = localized.NewSentinel(clitext.HostFaultMoveNoHost, "name the host to move the session to with --host")
)

// Mover moves a session, or tells what the move would do.
type Mover interface {
	Move(ctx context.Context, request relocation.Request) (relocation.Receipt, error)
	Check(ctx context.Context, request relocation.Request) relocation.Forecast
}

// Needs is what the command asks of its host. Language tells the language of a session, and LocalHost is the name a person
// gives to the machine the daemon runs on. Explain writes a refusal in a language.
type Needs struct {
	Messages  *clitext.Messages
	Mover     Mover
	Language  func(session string) i18n.Language
	LocalHost string
	Explain   func(lang i18n.Language, refusal error) error
}

// Leaf returns the command that moves a session, under the name that name gives it.
func Leaf(name func(verb string) command.Name, needs Needs) command.LeafNode {
	return command.Leaf(name("move"), contracts.EffectAdmin, needs.move).
		Bound(relocation.WaitLimit+relocation.RunLimit).
		Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAll).
		Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionMoveName, true).
		Param(paramHost, clitext.CmdParamSessionMoveHost, true).
		Param(paramWait, clitext.CmdParamSessionMoveWait, false).
		Param(paramCheck, clitext.CmdParamSessionMoveCheck, false)
}

func (n Needs) move(ctx context.Context, input command.Input) (contracts.Result, error) {
	request, err := n.request(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	if input.Bool(paramCheck) {
		return n.forecast(request, n.Mover.Check(ctx, request)), nil
	}
	receipt, err := n.Mover.Move(ctx, request)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.text(receipt, request.Session, n.label(request.Host))), nil
}

func (n Needs) request(ctx context.Context, input command.Input) (relocation.Request, error) {
	session := strings.TrimSpace(input.Get(paramName))
	if session == "" {
		return relocation.Request{}, errNoName
	}
	host := strings.TrimSpace(input.Get(paramHost))
	if host == "" {
		return relocation.Request{}, errNoHost
	}
	if host == n.LocalHost {
		host = ""
	}
	return relocation.Request{
		Session: session,
		Host:    host,
		Caller:  authz.PrincipalFrom(ctx).Session,
		Wait:    input.Bool(paramWait),
	}, nil
}

func (n Needs) label(host string) string {
	if host == "" {
		return n.LocalHost
	}
	return host
}

func (n Needs) text(receipt relocation.Receipt, session, host string) string {
	lang := i18n.Resolve(n.Language(session))
	text := n.Messages.For(lang).Text(outcomeKey(receipt), clitext.Params{clitext.ParamName: session, clitext.ParamHost: host})
	if receipt.OriginLeft != nil {
		text += "\n" + n.Messages.CausedText(lang, receipt.OriginLeft, clitext.SessionMoveOriginLeft, clitext.Params{clitext.ParamName: session})
	}
	return text
}

func outcomeKey(receipt relocation.Receipt) clitext.Key {
	switch {
	case receipt.Postponed:
		return clitext.SessionMoveDeferred
	case receipt.Resumed:
		return clitext.SessionMoved
	default:
		return clitext.SessionMovedNoResume
	}
}
