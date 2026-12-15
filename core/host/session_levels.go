package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

type deliveryClass int

const (
	deliveryStream deliveryClass = iota
	deliveryReply
	deliveryAgreement
)

func deliveryClassOf(event contracts.Event) deliveryClass {
	if event.T == eventwire.EventReply {
		return deliveryReply
	}
	return deliveryStream
}

func levelAdmits(level string, class deliveryClass) bool {
	if level == followAgreement {
		return class != deliveryStream
	}
	return true
}

func (d *sessionDriver) eachGatewayFor(class deliveryClass, visit func(index int, gateway contracts.GatewaySet)) {
	d.bindMu.RLock()
	gateways, levels := d.gateways, d.levels
	d.bindMu.RUnlock()
	for index, gateway := range gateways {
		if gateway.Gateway != nil && !levelAdmits(levels[gateway.Gateway.Manifest().Kind], class) {
			continue
		}
		visit(index, gateway)
	}
}
