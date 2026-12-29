package backends

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

var errNotStarted = errors.New("test backend is not started")

func withoutCommand(kind string) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Backend:  func(context.Context, contracts.PluginConfig) (backend.Backend, error) { return nil, errNotStarted },
	}
}

func withCommand(kind, cmd string) plugin.Plugin {
	declared := withoutCommand(kind)
	declared.Manifest.Config = []contracts.Setting{{Key: commandSetting, Default: cmd}}
	return declared
}

func serving(kind string, models ...contracts.ModelSpec) plugin.Plugin {
	declared := withoutCommand(kind)
	declared.Discover = func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) { return models, nil }
	return declared
}

func native(id string) contracts.ModelSpec {
	return contracts.ModelSpec{ID: id, Label: id, Arg: id, Route: contracts.RouteNative}
}

func twoVendors() []plugin.Plugin {
	return []plugin.Plugin{serving("alpha", native("a-native")), serving("beta", native("b-native"))}
}

type noPrices struct{}

func (noPrices) Load() modelcatalog.PriceOf {
	return func(string) (modelcatalog.Price, bool) { return modelcatalog.Price{}, false }
}

func (noPrices) Refresh(context.Context) error { return nil }

func unlisted(t *testing.T, installed []plugin.Plugin) Chooser {
	t.Helper()
	models := modelcatalog.New(modelcatalog.Needs{
		Messages: clitext.NewMessages(),
		Dir:      t.TempDir(),
		Gateway:  func() (contracts.GatewayCreds, error) { return contracts.NewGatewayCreds("", "") },
		Accounts: func() ([]modelcatalog.Account, error) { return nil, nil },
		Prices:   noPrices{},
	})
	return Chooser{Installed: installed, Models: models}
}

func listed(t *testing.T, installed []plugin.Plugin) Chooser {
	t.Helper()
	chooser := unlisted(t, installed)
	for idx := range installed {
		kind := installed[idx].Manifest.Kind
		outcomes, err := chooser.Models.RefreshVendor(t.Context(), installed, kind)
		if err != nil || len(outcomes) != 1 || !outcomes[0].Refreshed {
			t.Fatalf("list the models of %s: outcomes = %+v, err = %v", kind, outcomes, err)
		}
	}
	return chooser
}
