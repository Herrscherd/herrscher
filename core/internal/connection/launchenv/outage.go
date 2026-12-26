package launchenv

import (
	"time"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

// Outage reports the vendors whose provider keys are all overloaded.
type Outage struct {
	keys  *keyproxy.Proxy
	clock func() time.Time
}

// NewOutage watches the keys of a proxy, which is nil when none runs.
func NewOutage(keys *keyproxy.Proxy, clock func() time.Time) Outage {
	return Outage{keys: keys, clock: clock}
}

// Down reports whether every key of the vendor's provider is overloaded.
func (o Outage) Down(vendor string) bool {
	gateway, _ := declaration.Gateway(vendor)
	if gateway.Provider == "" || o.keys == nil {
		return false
	}
	for _, pool := range o.keys.Pools(o.clock()) {
		if pool.Provider == gateway.Provider {
			return pool.Overloaded()
		}
	}
	return false
}
