// Package handovercmd declares the command that hands a session over to a new one: it reads its arguments, asks the desk, and
// renders what it answers.
package handovercmd

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/handover"
)

const (
	verb = "handoff"

	paramName    = "name"
	paramTo      = "to"
	paramProject = "project"
	paramModel   = "model"
	paramVendor  = "vendor"
	paramHost    = "host"
	paramAccount = "account"
	paramUnder   = "under"
	paramChannel = "channel-id"
)

// Desk hands a conversation over.
type Desk interface {
	HandOver(ctx context.Context, order handover.Order) (handover.Handover, error)
}

// Needs is what the command asks of its host. Language tells the language of a session, or of the operator when no session has
// that name, and Limit bounds the command.
type Needs struct {
	Messages *clitext.Messages
	Desk     Desk
	Language func(session string) i18n.Language
	Limit    time.Duration
}

// Leaf returns the command that hands a session over, under the name that name gives it.
func Leaf(name func(verb string) command.Name, needs Needs) command.LeafNode {
	return command.Leaf(name(verb), contracts.EffectSend, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, needs.Limit)
		defer cancel()
		return cli.Data(needs.handOver(ctx, input))
	}).Bound(needs.Limit).Reconciled(false).Sessions(command.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionHandoffName, false).
		Param(paramTo, clitext.CmdParamSessionHandoffTo, false).
		Param(paramProject, clitext.CmdParamSessionHandoffProject, false).
		Param(paramModel, clitext.CmdParamSessionHandoffModel, false).
		Param(paramVendor, clitext.CmdParamSessionHandoffVendor, false).
		Param(paramHost, clitext.CmdParamSessionHandoffHost, false).
		Param(paramAccount, clitext.CmdParamSessionHandoffAccount, false).
		Param(paramUnder, clitext.CmdParamSessionHandoffUnder, false).
		Param(paramChannel, clitext.CmdParamSessionHandoffChannelID, false)
}

func (n Needs) handOver(ctx context.Context, input command.Input) (string, error) {
	order := orderOf(authz.PrincipalFrom(ctx).Session, input)
	if order.Target == "" {
		return n.pointer(order.Source), nil
	}
	done, err := n.Desk.HandOver(ctx, order)
	if err != nil {
		return "", n.explain(err)
	}
	return n.report(order, done), nil
}

func orderOf(caller string, input command.Input) handover.Order {
	source := strings.TrimSpace(input.Get(paramName))
	if source == "" {
		source = caller
	}
	account, chosen := input.Lookup(paramAccount)
	return handover.Order{
		Caller:        caller,
		Source:        source,
		Target:        strings.TrimSpace(input.Get(paramTo)),
		Account:       account,
		AccountChosen: chosen,
		Destination: handover.Destination{
			Project: input.Get(paramProject),
			Model:   input.Get(paramModel),
			Vendor:  input.Get(paramVendor),
			Host:    input.Get(paramHost),
			Under:   input.Get(paramUnder),
			Channel: input.Get(paramChannel),
		},
	}
}

func (n Needs) pointer(source string) string {
	text := n.Messages.For(n.Language(source))
	where := text.Text(clitext.HostHandoffSession, nil)
	if source != "" {
		where = text.Text(clitext.ServeSessionFailed, clitext.Params{clitext.ParamName: source})
	}
	return text.Text(clitext.HostHandoffPointer, clitext.Params{clitext.ParamWhere: where, clitext.ParamTo: paramTo})
}

func (n Needs) report(order handover.Order, done handover.Handover) string {
	text := n.Messages.For(n.Language(order.Source))
	account := done.Account
	if account == "" {
		account = text.Text(clitext.SessionAccountVendorDefault, nil)
	}
	return text.Text(clitext.HostHandoffReport, clitext.Params{
		clitext.ParamTarget:  order.Target,
		clitext.ParamSource:  order.Source,
		clitext.ParamAccount: account,
		clitext.ParamReply:   strings.TrimSpace(done.Opened),
		clitext.ParamBrief:   strings.TrimSpace(done.Brief),
	})
}
