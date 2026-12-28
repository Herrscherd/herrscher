package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// WithLocalOperator carries the local operator principal into a command run in this process.
func WithLocalOperator(ctx context.Context) context.Context {
	return authz.WithPrincipal(ctx, authz.Principal{ID: authz.LocalPrincipal})
}

type resultDispatcher interface {
	Dispatch(context.Context, []string) (contracts.Result, error)
	WantsJSON([]string) bool
}

type asSession struct {
	disp     resultDispatcher
	session  string
	lang     languageSource
	messages *clitext.Messages
}

func (a asSession) Dispatch(ctx context.Context, args []string) (string, error) {
	res, err := a.disp.Dispatch(authz.WithPrincipal(ctx, authz.SessionPrincipal(a.session)), args)
	return cli.Render(a.messages, res, err, a.disp.WantsJSON(args), a.lang())
}

type asOperator struct {
	disp     resultDispatcher
	lang     languageSource
	messages *clitext.Messages
}

func (a asOperator) Dispatch(ctx context.Context, args []string) (string, error) {
	res, err := a.disp.Dispatch(WithLocalOperator(ctx), args)
	return cli.Render(a.messages, res, err, a.disp.WantsJSON(args), a.lang())
}

type asDevice struct {
	hub      *hub
	who      devicelink.Identity
	lang     languageSource
	messages *clitext.Messages
}

func (a asDevice) Dispatch(ctx context.Context, args []string) (string, error) {
	var res contracts.Result
	journal := a.hub.deviceJournal()
	call, err := journal.Begin(a.who, args)
	if err == nil {
		res, err = a.hub.Dispatch(authz.WithPrincipal(ctx, a.who.Principal), args)
	}
	journal.End(ctx, call, err)
	return cli.Render(a.messages, res, err, a.hub.WantsJSON(args), a.lang())
}

func (h *hub) deviceCommands(who devicelink.Identity) asDevice {
	return asDevice{hub: h, who: who, lang: h.languages.operator, messages: h.messages}
}
