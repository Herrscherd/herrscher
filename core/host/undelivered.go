package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func carriesText(event contracts.Event) bool {
	return event.Notice != nil || event.Text != ""
}

func undeliveredEvent(count int) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Notice: &contracts.Notice{Code: contracts.CodeNoticesUndelivered, Args: []contracts.Arg{contracts.Count(count)}}}
}

func (d *sessionDriver) countUndelivered(ctx context.Context, index int, gateway contracts.GatewaySet) {
	if gateway.Gateway == nil {
		return
	}
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.emitUndeliveredNow(ctx, index, &heldLoss{gateway: gateway, count: 1})
		return
	}
	if d.held.undelivered == nil {
		d.held.undelivered = make(map[int]*heldLoss)
	}
	addCount(d.held.undelivered, index, gateway, 1)
	d.held.mu.Unlock()
	select {
	case d.held.undeliveredSignal <- struct{}{}:
	default:
	}
}

func (d *sessionDriver) reportUndelivered(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.held.undeliveredSignal:
			d.flushUndelivered(ctx)
		}
	}
}

func (d *sessionDriver) flushUndelivered(ctx context.Context) {
	d.held.mu.Lock()
	pending := d.held.undelivered
	d.held.undelivered = nil
	d.held.mu.Unlock()
	for index, loss := range pending {
		d.emitToGateway(ctx, index, loss.gateway, d.stamp(undeliveredEvent(loss.count)))
	}
}

func (d *sessionDriver) emitUndeliveredNow(ctx context.Context, index int, loss *heldLoss) {
	if !d.emitWithin(ctx, index, loss.gateway, undeliveredEvent(loss.count)) {
		d.noticeLog.Warn("undelivered notices not reported, the gateway did not take the report in time", keySession, d.name, "count", loss.count)
	}
}
