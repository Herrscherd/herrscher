package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) announceQueue(change contracts.QueueOp, messageID string) {
	if d.publish == nil {
		return
	}
	d.publish(contracts.Event{T: eventwire.EventQueue, Value: messageID, Queue: &contracts.QueueChange{Op: change}, SessionIncarnation: d.incarnation})
}

func (d *sessionDriver) abandonDrained(ctx context.Context, drained []queued) {
	for index := range drained {
		if drained[index].parkID != "" {
			d.parked.Release(drained[index].parkID)
			continue
		}
		d.retireItem(ctx, drained[index])
	}
}

func abandonedEvent(item queued) contracts.Event {
	return contracts.Event{T: eventwire.EventAbandoned, Who: item.ev.Who, Text: item.ev.Text, TurnID: item.ev.TurnID}
}

func (d *sessionDriver) retireItem(ctx context.Context, item queued) {
	if item.read == nil || d.closingForGood.Load() {
		d.abandonItem(ctx, item)
	}
}

func (d *sessionDriver) retireUnstarted(ctx context.Context, item queued) {
	if item.read != nil && !d.closingForGood.Load() {
		return
	}
	d.abandonUnstarted(ctx, item)
}

func (d *sessionDriver) abandonItem(ctx context.Context, item queued) {
	defer item.read.Settle()
	if item.ev.T != eventwire.EventInput {
		return
	}
	d.failAwaitedReply(item.ev.TurnID, errSeedAbandoned)
	if item.exchange.sentBySession() {
		d.tapEvent(d.stamp(abandonedEvent(item)))
		return
	}
	d.fanOut(context.WithoutCancel(ctx), abandonedEvent(item))
}
