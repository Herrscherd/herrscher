package manage

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errNoGatewayCreds  = localized.CauseError("gateway-only with no gateway credentials: every session would fail to start")
	errIncompleteCreds = localized.CauseError("incomplete gateway credentials: the URL and the token go together")
)

type catalogFn func(context.Context, contracts.RoutePolicy) ([]host.CatalogEntry, error)

type relistFn func(ctx context.Context, vendor string) error

func liveCatalog(models *host.ModelDiscovery) catalogFn {
	return func(ctx context.Context, policy contracts.RoutePolicy) ([]host.CatalogEntry, error) {
		plugins := contracts.Default.Backends()
		err := models.EnsureListed(ctx, plugins)
		return host.Catalog(plugins, policy, models.Sources()), err
	}
}

func liveRelist(models *host.ModelDiscovery) relistFn {
	return func(ctx context.Context, vendor string) error {
		_, err := models.RefreshVendor(ctx, contracts.Default.Backends(), vendor)
		return err
	}
}
