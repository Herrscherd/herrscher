package host

import contracts "github.com/Herrscherd/herrscher-contracts"

const noSlot = -1

func (d *sessionDriver) assignSlots(gateways []contracts.GatewaySet) {
	if d.slots == nil {
		d.slots = make(map[string]int)
	}
	for _, gateway := range gateways {
		if gateway.Gateway == nil {
			continue
		}
		kind := gateway.Gateway.Manifest().Kind
		if _, known := d.slots[kind]; !known {
			d.slots[kind] = d.nextSlot
			d.nextSlot++
		}
	}
}

func (d *sessionDriver) slotOf(gateway contracts.GatewaySet) int {
	if gateway.Gateway == nil {
		return noSlot
	}
	slot, known := d.slots[gateway.Gateway.Manifest().Kind]
	if !known {
		return noSlot
	}
	return slot
}
