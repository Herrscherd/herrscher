package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func connectionLogRendered(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, relay *relayHub, store *state.State, input contracts.Input) (string, error) {
	res, err := connectionLogText(ctx, messages, relay, store, input)
	return cli.Render(cliMessages, res, err, input.JSON, lang)
}

func listConnectionsRendered(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, store *state.State, catalog connectionCatalog, asJSON bool) (string, error) {
	res, err := listConnections(ctx, messages, store, catalog, asJSON)
	return cli.Render(cliMessages, res, err, asJSON, i18n.English)
}

func listSharesRendered(ctx context.Context, cliMessages *clitext.Messages, store *state.State, input contracts.Input) (string, error) {
	res, err := listShares(ctx, store, input)
	return cli.Render(cliMessages, res, err, input.JSON, i18n.English)
}

func dispatchText(ctx context.Context, reg resultDispatcher, argv []string) (string, error) {
	res, err := reg.Dispatch(ctx, argv)
	return cli.Render(clitext.NewMessages(), res, err, reg.WantsJSON(argv), i18n.English)
}

func renderResult(res contracts.Result, asJSON bool) (string, error) {
	return cli.Render(clitext.NewMessages(), res, nil, asJSON, i18n.English)
}

func renderedOK(res contracts.Result, asJSON bool) (string, bool) {
	text, err := renderResult(res, asJSON)
	return text, err == nil
}
