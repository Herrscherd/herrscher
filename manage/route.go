package manage

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

var (
	errNoGatewayCreds  = clitext.NewMessageError(clitext.ManageErrNoGatewayCreds)
	errIncompleteCreds = clitext.NewMessageError(clitext.ManageErrIncompleteCreds)
)

type catalogFn func(contracts.RoutePolicy) ([]host.CatalogEntry, error)

func liveCatalog(models *host.ModelDiscovery) catalogFn {
	return func(p contracts.RoutePolicy) ([]host.CatalogEntry, error) {
		return host.CatalogWith(contracts.Default.Backends(), p, models.Sources())
	}
}
