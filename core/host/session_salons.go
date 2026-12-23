package host

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func (d *sessionDriver) salonOf(kind string) string {
	d.bindMu.RLock()
	defer d.bindMu.RUnlock()
	return d.salons[kind]
}

func (d *sessionDriver) releasedKind(kind string) bool {
	d.bindMu.RLock()
	defer d.bindMu.RUnlock()
	return d.released[kind]
}

func (d *sessionDriver) noteBindChange(previous, next []contracts.GatewaySet) {
	nextKinds := gatewayKinds(next)
	for _, kind := range gatewayKinds(previous) {
		if !slices.Contains(nextKinds, kind) {
			if d.released == nil {
				d.released = make(map[string]bool)
			}
			d.released[kind] = true
		}
	}
	for _, kind := range nextKinds {
		delete(d.released, kind)
	}
}

func gatewayKinds(gateways []contracts.GatewaySet) []string {
	kinds := make([]string, 0, len(gateways))
	for _, gateway := range gateways {
		if gateway.Gateway != nil {
			kinds = append(kinds, gateway.Gateway.Manifest().Kind)
		}
	}
	return kinds
}

func gatewayKind(gateway contracts.GatewaySet) string {
	if gateway.Gateway == nil {
		return ""
	}
	return gateway.Gateway.Manifest().Kind
}
