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
	if event.T == eventwire.EventReply && event.Done {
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

func (d *sessionDriver) noticeGateways() []contracts.GatewaySet {
	var admitted []contracts.GatewaySet
	d.eachGatewayFor(deliveryStream, func(_ int, gateway contracts.GatewaySet) {
		admitted = append(admitted, gateway)
	})
	return admitted
}

func (d *sessionDriver) eachGatewayFor(class deliveryClass, visit func(index int, gateway contracts.GatewaySet)) {
	d.bindMu.RLock()
	gateways, levels := d.gateways, d.levels
	slots := make([]int, len(gateways))
	for position, gateway := range gateways {
		slots[position] = d.slotOf(gateway)
	}
	d.bindMu.RUnlock()
	for position, gateway := range gateways {
		if gateway.Gateway != nil && !levelAdmits(levels[gateway.Gateway.Manifest().Kind], class) {
			continue
		}
		visit(slots[position], gateway)
	}
}
