package approvecmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func (c commands) mode(ctx context.Context, input command.Input) (contracts.Result, error) {
	session, mode := modeOperands(input)
	lang := c.Sessions.Language(session)
	if session == "" || mode == "" {
		usage := c.Messages.Line(lang, clitext.HostFaultApproveModeUsage, clitext.Params{clitext.ParamModes: clitext.Pipes(approval.ModeNames())})
		return contracts.Result{}, cli.Phrase(usage, modeSyntaxError{})
	}
	parsed, ok := approval.ParseMode(mode)
	if !ok {
		return contracts.Result{}, c.unknownMode(lang, mode)
	}
	if err := c.Sessions.SetMode(session, mode); err != nil {
		return contracts.Result{}, err
	}
	var confirmed clitext.Key = clitext.SessionModeSet
	if parsed == approval.ModeSmart && !c.RatesRisk() {
		confirmed = clitext.HostApproveSmartNoBackend
	}
	reply := c.Messages.For(lang).Text(confirmed, clitext.Params{clitext.ParamName: session, clitext.ParamMode: mode})
	return contracts.DataResult(reply + c.Sessions.Refreshed(ctx, session)), nil
}

func (c commands) unknownMode(lang i18n.Language, mode string) error {
	params := clitext.Params{clitext.ParamMode: mode, clitext.ParamModes: clitext.Choices(approval.ModeNames())}
	return cli.Phrase(c.Messages.Line(lang, clitext.HostFaultApproveModeUnknown, params), &unknownModeError{mode: mode})
}

func modeOperands(input command.Input) (string, string) {
	rest := input.Rest
	session := strings.TrimSpace(input.Get(paramSession))
	if session == "" && len(rest) > 0 {
		session, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	mode := strings.TrimSpace(input.Get(paramMode))
	if mode == "" && len(rest) > 0 {
		mode = strings.TrimSpace(rest[len(rest)-1])
	}
	return session, mode
}
