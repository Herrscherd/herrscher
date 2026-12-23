package host

import (
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const noSlot = -1

func gatewayIdentities(gateways []contracts.GatewaySet) []string {
	seen := make(map[string]int)
	identities := make([]string, len(gateways))
	for position, gateway := range gateways {
		if gateway.Gateway == nil {
			continue
		}
		kind := gateway.Gateway.Manifest().Kind
		identities[position] = kind + "#" + strconv.Itoa(seen[kind])
		seen[kind]++
	}
	return identities
}

func (d *sessionDriver) assignSlots(gateways []contracts.GatewaySet) {
	if d.slots == nil {
		d.slots = make(map[string]int)
	}
	for _, identity := range gatewayIdentities(gateways) {
		if identity == "" {
			continue
		}
		if _, known := d.slots[identity]; !known {
			d.slots[identity] = d.nextSlot
			d.nextSlot++
		}
	}
}

func (d *sessionDriver) slotsOf(gateways []contracts.GatewaySet) []int {
	identities := gatewayIdentities(gateways)
	slots := make([]int, len(gateways))
	for position, identity := range identities {
		slot, known := d.slots[identity]
		if identity == "" || !known {
			slot = noSlot
		}
		slots[position] = slot
	}
	return slots
}
