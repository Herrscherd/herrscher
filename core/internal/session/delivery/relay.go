package delivery

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

// Relay is an event waiting for the session to show it between two turns.
type Relay struct {
	room            audience.Room
	event           contracts.Event
	bypassElsewhere bool
	notice          *contracts.Notice
	released        bool
	lost            int
}

func (r *Relay) unread() int {
	if r.lost > 0 {
		return r.lost
	}
	if r.released || r.notice != nil {
		return 1
	}
	return lostTexts(r.event)
}

// Relay queues an event for every follower of the whole session.
func (d *Delivery) Relay(ctx context.Context, event contracts.Event) {
	for _, room := range d.needs.Audience.Rooms(audience.Stream) {
		if room.Gateway != nil && d.Admits(room, event) {
			d.relayTo(ctx, Relay{room: room, event: event, bypassElsewhere: true})
		}
	}
}

// Relays gives the events to hand to Show, one at a time.
func (d *Delivery) Relays() <-chan Relay {
	return d.relays
}

// Show sends a queued event to its follower, or keeps it for the end of the
// quiet hours. When the turn answers another place, saidElsewhere, only what
// must be told anyway goes out. Once ctx is over the event is counted as lost.
func (d *Delivery) Show(ctx context.Context, relay Relay, saidElsewhere bool) {
	switch {
	case ctx.Err() != nil:
		d.countAfterStop(ctx, relay.room, relay.unread())
	case saidElsewhere && !relay.bypassElsewhere:
	case relay.lost > 0:
		d.Emit(ctx, relay.room, heldLossEvent(relay.lost))
	case !relay.released && d.waits(relay):
		d.holdAndShowState(ctx, relay)
	default:
		d.emitAdmitted(ctx, relay.room, relay.event)
	}
}

func (d *Delivery) waits(relay Relay) bool {
	return d.needs.Quiet.HoldsEvent(relay.event) || (relay.notice != nil && d.needs.Quiet.Holds(*relay.notice, false))
}

func (d *Delivery) relayTo(ctx context.Context, relay Relay) {
	queued, closed := d.queueRelay(relay)
	switch {
	case queued:
	case closed:
		d.log.Warn("event arrived after the session stopped, counted as lost", keyEvent, relay.event.Body.Type())
		d.countAfterStop(ctx, relay.room, relay.unread())
	default:
		d.log.Warn("event dropped, the relay queue is full", keyEvent, relay.event.Body.Type(), keyGateway, relay.room.Kind())
		if lost := lostTexts(relay.event); lost > 0 {
			d.countUndelivered(relay.room, lost)
		}
	}
}

func (d *Delivery) relayOrWait(ctx context.Context, relay Relay) {
	queued, closed := d.queueRelay(relay)
	switch {
	case queued:
	case closed:
		d.countAfterStop(ctx, relay.room, relay.unread())
	default:
		select {
		case d.relays <- relay:
		case <-d.done:
			d.countAfterStop(ctx, relay.room, relay.unread())
		}
	}
}

func (d *Delivery) queueRelay(relay Relay) (bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false, true
	}
	select {
	case d.relays <- relay:
		return true, false
	default:
		return false, false
	}
}
