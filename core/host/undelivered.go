package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func displaysOrApplies(event contracts.Event) bool {
	return event.Text != "" || event.Notice != nil || event.Project != ""
}

func lostTexts(event contracts.Event) int {
	if !displaysOrApplies(event) {
		return 0
	}
	if event.Notice == nil || (event.Notice.Code != contracts.CodeHeldNoticesLost && event.Notice.Code != contracts.CodeNoticesUndelivered) {
		return 1
	}
	for _, arg := range event.Notice.Args {
		if count, ok := arg.Value().(int); ok && arg.Kind() == contracts.ArgCount {
			return count
		}
	}
	return 1
}

func undeliveredEvent(count int) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Notice: &contracts.Notice{Code: contracts.CodeNoticesUndelivered, Args: []contracts.Arg{contracts.Count(count)}}}
}

func (d *sessionDriver) countUndelivered(index int, gateway contracts.GatewaySet, count int) {
	if gateway.Gateway == nil {
		return
	}
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.noticeLog.Warn("undelivered notice counted after the session stopped, not reported", keySession, d.name, "gateway", gateway.Gateway.Manifest().Kind)
		return
	}
	if d.held.undelivered == nil {
		d.held.undelivered = make(map[int]*heldLoss)
	}
	addCount(d.held.undelivered, index, gateway, count)
	d.held.mu.Unlock()
	d.signalUndelivered()
}

func (d *sessionDriver) signalUndelivered() {
	select {
	case d.held.undeliveredSignal <- struct{}{}:
	default:
	}
}

func (d *sessionDriver) countReleasedDrop(count int) {
	if count == 0 {
		return
	}
	d.bindMu.RLock()
	bound := d.gateways
	slots := d.slotsOf(bound)
	d.bindMu.RUnlock()
	for position, survivor := range bound {
		if survivor.Gateway != nil {
			d.countUndelivered(slots[position], survivor, count)
			return
		}
	}
	d.countStranded(count)
}

func (d *sessionDriver) countStranded(count int) {
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.noticeLog.Warn("text dropped after the session stopped with no gateway left, not reported", keySession, d.name)
		return
	}
	d.held.stranded += count
	d.held.mu.Unlock()
}

func (d *sessionDriver) reportStranded() {
	d.bindMu.RLock()
	bound := d.gateways
	slots := d.slotsOf(bound)
	d.bindMu.RUnlock()
	for position, survivor := range bound {
		if survivor.Gateway != nil {
			d.moveStranded(slots[position], survivor)
			return
		}
	}
}

func (d *sessionDriver) moveStranded(index int, gateway contracts.GatewaySet) {
	d.held.mu.Lock()
	if d.held.closed || d.held.stranded == 0 {
		d.held.mu.Unlock()
		return
	}
	if d.held.undelivered == nil {
		d.held.undelivered = make(map[int]*heldLoss)
	}
	addCount(d.held.undelivered, index, gateway, d.held.stranded)
	d.held.stranded = 0
	d.held.mu.Unlock()
	d.signalUndelivered()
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
	reports := make([]report, 0, len(pending))
	for index, loss := range pending {
		reports = append(reports, report{index: index, gateway: loss.gateway, event: undeliveredEvent(loss.count), count: loss.count})
	}
	d.restoreRefused(d.emitReports(ctx, reports))
}

func (d *sessionDriver) restoreRefused(refused []report) {
	if len(refused) == 0 {
		return
	}
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.logRefused(refused)
		return
	}
	if d.held.undelivered == nil {
		d.held.undelivered = make(map[int]*heldLoss)
	}
	for index := range refused {
		addCount(d.held.undelivered, refused[index].index, refused[index].gateway, refused[index].count)
	}
	d.held.mu.Unlock()
}
