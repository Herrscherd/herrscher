package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) announceQueue(change contracts.QueueOp, messageID string) {
	if d.emitTap == nil {
		return
	}
	d.emitTap(contracts.Event{T: eventwire.EventQueue, Value: messageID, Queue: &contracts.QueueChange{Op: change}, SessionIncarnation: d.incarnation})
}

func (d *sessionDriver) abandonDrained(ctx context.Context, drained []*pendingInput) {
	for _, entry := range drained {
		if entry.item.ev.T != eventwire.EventInput {
			continue
		}
		d.queue.announce(contracts.QueueDropped, entry.id)
		d.abandonItem(ctx, entry.item)
	}
}

func (d *sessionDriver) abandonItem(ctx context.Context, item queued) {
	if item.ev.T != eventwire.EventInput {
		return
	}
	d.fanOut(context.WithoutCancel(ctx), contracts.Event{T: eventwire.EventAbandoned, Who: item.ev.Who, Text: item.ev.Text, TurnID: item.ev.TurnID})
}
