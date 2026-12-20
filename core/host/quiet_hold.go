package host

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const maxHeldTexts = 256

type heldTexts struct {
	mu      sync.Mutex
	relays  []relayedEvent
	notices []noticeDelivery
	armed   bool
}

func (d *sessionDriver) heldRelay(ctx context.Context, relay relayedEvent) bool {
	if !d.quiet.holdsEvent(relay.event) && (relay.notice == nil || !d.quiet.holds(*relay.notice, false)) {
		return false
	}
	d.holdAndEmitState(ctx, relay)
	return true
}

func (d *sessionDriver) holdAndEmitState(ctx context.Context, relay relayedEvent) {
	d.holdRelay(relay)
	if state, ok := stateOnly(relay.event); ok {
		d.emitToGateway(ctx, relay.index, relay.gateway, d.stamp(state))
	}
}

func stateOnly(event contracts.Event) (contracts.Event, bool) {
	if event.T == eventwire.EventStatus {
		return contracts.Event{}, false
	}
	event.Text = ""
	event.Notice = nil
	return event, true
}

func (d *sessionDriver) holdRelay(relay relayedEvent) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.heldCountLocked() >= maxHeldTexts {
		d.noticeLog.Warn("held text dropped, the quiet window holds too many", keySession, d.name, "event", relay.event.T)
		return
	}
	d.held.relays = append(d.held.relays, relay)
	d.armReleaseLocked()
}

func (d *sessionDriver) holdNotice(delivery noticeDelivery) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.heldCountLocked() >= maxHeldTexts {
		d.noticeLog.Warn("held notice dropped, the quiet window holds too many", keySession, d.name, "code", delivery.notice.Code)
		return
	}
	d.held.notices = append(d.held.notices, delivery)
	d.armReleaseLocked()
}

func (d *sessionDriver) heldCountLocked() int {
	return len(d.held.relays) + len(d.held.notices)
}

func (d *sessionDriver) armReleaseLocked() {
	if d.held.armed {
		return
	}
	d.held.armed = true
	d.quiet.arm(d.releaseHeld)
}

func (d *sessionDriver) releaseHeld() {
	d.held.mu.Lock()
	relays, notices := d.held.relays, d.held.notices
	d.held.relays, d.held.notices, d.held.armed = nil, nil, false
	d.held.mu.Unlock()
	for index := range relays {
		relays[index].released = true
		select {
		case d.relays <- relays[index]:
		default:
			d.noticeLog.Warn("held event dropped at the end of the quiet window, the relay queue is full", keySession, d.name, "event", relays[index].event.T)
		}
	}
	for index := range notices {
		notices[index].released = true
		select {
		case d.notices <- notices[index]:
		default:
			d.noticeLog.Warn("held notice dropped at the end of the quiet window, the gateway's queue is full", keySession, d.name, "code", notices[index].notice.Code)
		}
	}
}
