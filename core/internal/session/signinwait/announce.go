package signinwait

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const serverSeparator = ", "

// Withdraw takes back a message once nobody has to act on it.
type Withdraw func(context.Context)

// Request carries the sign in messages of one wait out of the conversation: Post to the operator, Tell to the gateways. The next run takes them back when this one dies before the wait ends.
type Request interface {
	Post(ctx context.Context, notice contracts.Notice) Withdraw
	Tell(ctx context.Context, notice contracts.Notice) Withdraw
}

// Announcer tells the people of a session which servers a turn waits for. Show writes in the conversation, Open starts the request of one wait, Tell reaches the gateways for good, and Command is what a person runs to sign in to a server.
type Announcer struct {
	Show    func(ctx context.Context, notice contracts.Notice)
	Open    func() Request
	Tell    func(ctx context.Context, notice contracts.Notice)
	Command func(server string) string
}

// Ask asks for the sign in of each server and returns what takes the request back.
func (a Announcer) Ask(ctx context.Context, servers []string) func(context.Context) {
	request := a.Open()
	withdrawals := make([]Withdraw, 0, len(servers))
	for _, server := range servers {
		withdrawals = append(withdrawals, a.announce(ctx, request, a.required(server)))
	}
	return func(withdrawCtx context.Context) {
		for _, withdraw := range withdrawals {
			withdraw(withdrawCtx)
		}
	}
}

func (a Announcer) announce(ctx context.Context, request Request, notice contracts.Notice) Withdraw {
	a.Show(ctx, notice)
	withdraw := request.Post(ctx, notice)
	forget := request.Tell(ctx, notice)
	return func(withdrawCtx context.Context) {
		forget(withdrawCtx)
		withdraw(withdrawCtx)
	}
}

// GiveUp tells that the turn stopped waiting for servers.
func (a Announcer) GiveUp(ctx context.Context, servers []string) {
	notice := contracts.Notice{Code: contracts.CodeMCPSignInExpired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamNames, strings.Join(servers, serverSeparator)),
	}}
	a.Show(ctx, notice)
	a.Tell(ctx, notice)
}

func (a Announcer) required(server string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPSignInRequired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamName, server),
		contracts.Text(clitext.ParamCommand, a.Command(server)),
	}}
}
