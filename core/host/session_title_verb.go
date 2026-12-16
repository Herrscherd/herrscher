package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionTitleVerb(cliMessages *clitext.Messages, store *state.State, operator languageSource) (contracts.Cmd, error) {
	return contracts.New(nsSession, "set-title").
		Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionSetTitle).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramTitle, clitext.CmdParamSessionSetTitleTitle, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(setSessionTitle(cliMessages, store, operator(), input.Get(paramName), input.Get(paramTitle)))
		})
}

func setSessionTitle(cliMessages *clitext.Messages, store *state.State, operator i18n.Language, name, raw string) (string, error) {
	title, err := state.ParseSessionTitle(raw)
	if err != nil {
		return "", err
	}
	found, err := store.SetSessionTitle(name, title)
	if err != nil {
		return "", err
	}
	if !found {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	if title.String() == "" {
		return replyText(cliMessages, operator).Text(clitext.HostSessionTitleReset, clitext.Params{clitext.ParamName: name}), nil
	}
	return replyText(cliMessages, operator).Text(clitext.HostSessionTitleSet, clitext.Params{clitext.ParamName: name, clitext.ParamTitle: title.String()}), nil
}
