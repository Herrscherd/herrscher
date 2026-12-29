package manage

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

var (
	errNoGatewayCreds  = localized.CauseError("gateway-only with no gateway credentials: every session would fail to start")
	errIncompleteCreds = localized.CauseError("incomplete gateway credentials: the URL and the token go together")
)

type catalogFn func(context.Context, contracts.RoutePolicy) ([]modelcatalog.Entry, error)

type relistFn func(ctx context.Context, vendor string) error

func liveCatalog(models *modelcatalog.Discovery) catalogFn {
	return func(ctx context.Context, policy contracts.RoutePolicy) ([]modelcatalog.Entry, error) {
		plugins := plugin.Default.Backends()
		err := models.EnsureListed(ctx, plugins)
		return modelcatalog.Offered(plugins, policy, models.Sources()), err
	}
}

func liveRelist(models *modelcatalog.Discovery) relistFn {
	return func(ctx context.Context, vendor string) error {
		_, err := models.RefreshVendor(ctx, plugin.Default.Backends(), vendor)
		return err
	}
}
