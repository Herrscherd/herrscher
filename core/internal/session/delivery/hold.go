package delivery

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

const maxHeld = 256

type heldItem struct {
	room   audience.Room
	relay  *Relay
	notice *noticeDelivery
}

func (h *heldItem) trace() (string, any) {
	if h.relay != nil {
		return keyEvent, h.relay.event.T
	}
	return keyCode, h.notice.notice.Code
}

func (h *heldItem) unread() int {
	if h.relay != nil {
		return h.relay.unread()
	}
	return 1
}

// Hold keeps an event for the end of the quiet hours. What the event says of
// the state of the session, without its text, goes out now.
func (d *Delivery) Hold(ctx context.Context, room audience.Room, event contracts.Event) {
	d.holdAndShowState(ctx, Relay{room: room, event: event})
}

func (d *Delivery) holdAndShowState(ctx context.Context, relay Relay) {
	d.hold(ctx, heldItem{room: relay.room, relay: &relay})
	state, ok, err := stateOnly(relay.event)
	if err != nil {
		d.log.Warn("state of a held event not sent, its payload does not decode", keyEvent, relay.event.T, keyErr, err)
		return
	}
	if ok {
		d.Emit(ctx, relay.room, state)
	}
}

func (d *Delivery) holdNotice(ctx context.Context, delivery noticeDelivery) {
	d.hold(ctx, heldItem{room: delivery.room, notice: &delivery})
}

func (d *Delivery) hold(ctx context.Context, item heldItem) {
	key, value := item.trace()
	switch d.keep(item) {
	case keptBack:
	case keptTooMany:
		d.log.Warn("held text counted as lost, the quiet window holds too many", key, value)
	case keptTooLate:
		d.log.Warn("held text arrived after the session stopped, not sent", key, value)
		d.countAfterStop(ctx, item.room, item.unread())
	}
}

type keeping int

const (
	keptBack keeping = iota
	keptTooMany
	keptTooLate
)

func (d *Delivery) keep(item heldItem) keeping {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.closed:
		return keptTooLate
	case d.stopped:
		d.cut.add(item.room, 1)
	case len(d.held) >= maxHeld:
		d.lost.add(item.room, 1)
		return keptTooMany
	default:
		d.held = append(d.held, item)
		d.armLocked()
	}
	return keptBack
}

func (d *Delivery) armLocked() {
	if d.armed {
		return
	}
	d.armed = true
	d.needs.Quiet.Arm(d.release)
}

type release struct {
	room  audience.Room
	items []heldItem
	lost  int
}

func (d *Delivery) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		d.log.Warn("held texts not released, the session stopped")
		return
	}
	for _, room := range d.takeHeldLocked() {
		d.goRelease(func() { d.releaseRoom(room) })
	}
}

func (d *Delivery) takeHeldLocked() map[int]*release {
	rooms := make(map[int]*release)
	roomOf := func(room audience.Room) *release {
		if rooms[room.Place] == nil {
			rooms[room.Place] = &release{room: room}
		}
		return rooms[room.Place]
	}
	for index := range d.held {
		room := roomOf(d.held[index].room)
		room.items = append(room.items, d.held[index])
	}
	for _, known := range d.lost {
		roomOf(known.room).lost = known.count
	}
	d.held, d.lost, d.armed = nil, make(tally), false
	return rooms
}

func (d *Delivery) releaseRoom(room *release) {
	lost := room.lost
	if len(room.items) > 0 {
		lost += d.releaseItems(room.items)
	}
	if lost > 0 {
		d.queueLoss(room.room, lost)
	}
}

func (d *Delivery) releaseItems(items []heldItem) int {
	deadline := d.needs.After(releaseWait)
	for index := range items {
		if !d.requeue(items[index], deadline) {
			return len(items) - index
		}
	}
	return 0
}

func (d *Delivery) requeue(item heldItem, deadline <-chan time.Time) bool {
	select {
	case <-deadline:
		return false
	default:
	}
	var relays chan<- Relay
	var notices chan<- noticeDelivery
	var relay Relay
	var notice noticeDelivery
	if item.relay != nil {
		relays, relay = d.relays, *item.relay
		relay.released = true
	} else {
		notices, notice = d.notices, *item.notice
		notice.released = true
	}
	select {
	case relays <- relay:
		return true
	case notices <- notice:
		return true
	case <-deadline:
		return false
	case <-d.done:
		return false
	}
}

func (d *Delivery) queueLoss(room audience.Room, count int) {
	select {
	case d.relays <- Relay{room: room, released: true, bypassElsewhere: true, lost: count}:
	case <-d.done:
		d.recordCut(room, count)
	}
}
