package host

import (
	"slices"
	"sync/atomic"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

type sendCutoff struct {
	removed atomic.Pointer[[]string]
}

func (c *sendCutoff) cutKinds(kinds []string) {
	if c == nil || len(kinds) == 0 {
		return
	}
	merged := slices.Clone(kinds)
	if current := c.removed.Load(); current != nil {
		merged = append(merged, *current...)
	}
	c.removed.Store(&merged)
}

func (c *sendCutoff) cuts(gateway contracts.GatewaySet) bool {
	if c == nil {
		return false
	}
	removed := c.removed.Load()
	return removed != nil && slices.Contains(*removed, gatewayKind(gateway))
}

func (c *sendCutoff) passes(gateway contracts.GatewaySet, event contracts.Event) bool {
	return event.T == eventwire.EventAbandoned || !c.cuts(gateway)
}

func gatewayKind(gateway contracts.GatewaySet) string {
	if gateway.Gateway == nil {
		return ""
	}
	return gateway.Gateway.Manifest().Kind
}

func removedGateways(old, kept []string) []string {
	var removed []string
	for _, kind := range old {
		if !slices.Contains(kept, kind) {
			removed = append(removed, kind)
		}
	}
	return removed
}
