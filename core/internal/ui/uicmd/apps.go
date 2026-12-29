package uicmd

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/ui"
)

type summaryView struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Served   bool   `json:"served"`
}

type appView struct {
	Revision string          `json:"revision"`
	App      json.RawMessage `json:"app"`
}

func (c commands) apps(ctx context.Context, _ command.Input) (contracts.Result, error) {
	apps, err := c.Apps.List(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	views := make([]summaryView, 0, len(apps))
	for _, app := range apps {
		views = append(views, summaryView(app))
	}
	return answer(views)
}

func (c commands) app(ctx context.Context, input command.Input) (contracts.Result, error) {
	app, err := c.Apps.Get(ctx, input.Get(paramAppID))
	if err != nil {
		return contracts.Result{}, err
	}
	return answer(appView{Revision: app.Revision(), App: json.RawMessage(app)})
}

func (c commands) setApp(ctx context.Context, input command.Input) (contracts.Result, error) {
	document := ui.Content(input.Get(paramApp))
	if err := c.Apps.Set(ctx, input.Get(paramAppID), document, expected(input)); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(document.Revision()), nil
}

func (c commands) deleteApp(ctx context.Context, input command.Input) (contracts.Result, error) {
	return contracts.Result{}, c.Apps.Delete(ctx, input.Get(paramAppID), expected(input))
}
