package manage

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errNoGatewayCreds  = localized.CauseError("gateway-only with no gateway credentials: every session would fail to start")
	errIncompleteCreds = localized.CauseError("incomplete gateway credentials: the URL and the token go together")
)

type catalogFn func(contracts.RoutePolicy) ([]host.CatalogEntry, error)

func liveCatalog(models *host.ModelDiscovery) catalogFn {
	return func(p contracts.RoutePolicy) ([]host.CatalogEntry, error) {
		return host.CatalogWith(contracts.Default.Backends(), p, models.Sources())
	}
}
