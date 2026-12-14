package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/keyproxy"
)

type keyOutage struct {
	keys *keyproxy.Proxy
}

func (o keyOutage) Down(vendor string) bool {
	provider, routed := providerByVendor(vendor)
	if !routed || o.keys == nil {
		return false
	}
	for _, pool := range o.keys.Pools(time.Now()) {
		if pool.Provider == provider {
			return pool.Overloaded()
		}
	}
	return false
}
