package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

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
