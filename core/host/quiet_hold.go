package host

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const (
	maxHeldTexts    = 256
	releaseSendWait = 10 * time.Second
)

type heldLoss struct {
	gateway contracts.GatewaySet
	count   int
}

type heldTexts struct {
	mu      sync.Mutex
	relays  []relayedEvent
	notices []noticeDelivery
	lost    map[int]*heldLoss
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
	state, ok, err := stateOnly(relay.event)
	if err != nil {
		d.noticeLog.Warn("state of a held event not sent, its payload does not decode", keySession, d.name, "event", relay.event.T, "err", err)
		return
	}
	if ok {
		d.emitToGateway(ctx, relay.index, relay.gateway, d.stamp(state))
	}
}

func stateOnly(event contracts.Event) (contracts.Event, bool, error) {
	if event.T == eventwire.EventStatus {
		return contracts.Event{}, false, nil
	}
	event.Text = ""
	event.Notice = nil
	switch event.T {
	case eventwire.EventCompactionDone:
		done, err := eventwire.DecodeCompactionDone(event.Value)
		if err != nil {
			return contracts.Event{}, false, err
		}
		done.Notice = nil
		value, err := protocol.EncodeCompactionDone(done)
		if err != nil {
			return contracts.Event{}, false, err
		}
		event.Value = value
	case eventwire.EventCompactionFailed:
		failure, err := eventwire.DecodeCompactionFailure(event.Value)
		if err != nil {
			return contracts.Event{}, false, err
		}
		failure.Notice = nil
		value, err := protocol.EncodeCompactionFailure(failure)
		if err != nil {
			return contracts.Event{}, false, err
		}
		event.Value = value
	}
	return event, true, nil
}

func (d *sessionDriver) holdRelay(relay relayedEvent) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.heldCountLocked() >= maxHeldTexts {
		d.recordLossLocked(relay.index, relay.gateway)
		d.noticeLog.Warn("held text counted as lost, the quiet window holds too many", keySession, d.name, "event", relay.event.T)
		return
	}
	d.held.relays = append(d.held.relays, relay)
	d.armReleaseLocked()
}

func (d *sessionDriver) holdNotice(delivery noticeDelivery) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.heldCountLocked() >= maxHeldTexts {
		d.recordLossLocked(delivery.index, delivery.gateway)
		d.noticeLog.Warn("held notice counted as lost, the quiet window holds too many", keySession, d.name, "code", delivery.notice.Code)
		return
	}
	d.held.notices = append(d.held.notices, delivery)
	d.armReleaseLocked()
}

func (d *sessionDriver) heldCountLocked() int {
	return len(d.held.relays) + len(d.held.notices)
}

func (d *sessionDriver) recordLossLocked(index int, gateway contracts.GatewaySet) {
	if d.held.lost == nil {
		d.held.lost = make(map[int]*heldLoss)
	}
	addLoss(d.held.lost, index, gateway)
}

func addLoss(losses map[int]*heldLoss, index int, gateway contracts.GatewaySet) {
	loss := losses[index]
	if loss == nil {
		loss = &heldLoss{gateway: gateway}
		losses[index] = loss
	}
	loss.count++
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
	relays, notices, lost := d.held.relays, d.held.notices, d.held.lost
	d.held.relays, d.held.notices, d.held.lost, d.held.armed = nil, nil, nil, false
	d.held.mu.Unlock()
	losses := make(map[int]*heldLoss, len(lost))
	for index, loss := range lost {
		losses[index] = &heldLoss{gateway: loss.gateway, count: loss.count}
	}
	for index := range relays {
		relays[index].released = true
		if !sendWithin(d.relays, relays[index]) {
			addLoss(losses, relays[index].index, relays[index].gateway)
		}
	}
	for index := range notices {
		notices[index].released = true
		if !sendWithin(d.notices, notices[index]) {
			addLoss(losses, notices[index].index, notices[index].gateway)
		}
	}
	for index, loss := range losses {
		if !sendWithin(d.relays, relayedEvent{index: index, gateway: loss.gateway, released: true, lost: loss.count}) {
			d.noticeLog.Warn("held text loss not reported, the relay queue stayed full", keySession, d.name, "count", loss.count)
		}
	}
}

func sendWithin[T any](queue chan<- T, value T) bool {
	timer := time.NewTimer(releaseSendWait)
	defer timer.Stop()
	select {
	case queue <- value:
		return true
	case <-timer.C:
		return false
	}
}

func (d *sessionDriver) heldLossEvent(count int) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Text: d.hostText(msgHeldLost, map[string]any{countParam: count})}
}
