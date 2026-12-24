package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const paramTitle = "title"

func sessionTitleLeaf(name func(string) contracts.Name, messages *clitext.Messages, store *state.State, operator languageSource) contracts.LeafNode {
	return contracts.Leaf(name("set-title"), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(setSessionTitle(messages, store, operator(), input.Get(paramName), input.Get(paramTitle)))
	}).Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramTitle, clitext.CmdParamSessionSetTitleTitle, true)
}

func setSessionTitle(messages *clitext.Messages, store *state.State, operator i18n.Language, name, raw string) (string, error) {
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
		return messages.For(operator).Text(clitext.HostSessionTitleReset, clitext.Params{clitext.ParamName: name}), nil
	}
	return messages.For(operator).Text(clitext.HostSessionTitleSet, clitext.Params{clitext.ParamName: name, clitext.ParamTitle: title.String()}), nil
}
