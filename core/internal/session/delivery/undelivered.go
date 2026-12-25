package delivery

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

// Followed tells the delivery that the followers changed: what was lost while
// nobody followed the session is told to the first one there.
func (d *Delivery) Followed() {
	survivor, ok := d.needs.Audience.First()
	if !ok {
		return
	}
	d.mu.Lock()
	moved := !d.closed && d.stranded > 0
	if moved {
		d.undelivered.add(survivor, d.stranded)
		d.stranded = 0
	}
	d.mu.Unlock()
	if moved {
		d.signalUndelivered()
	}
}

func (d *Delivery) countUndelivered(room audience.Room, count int) {
	if room.Gateway == nil {
		return
	}
	d.mu.Lock()
	closed := d.closed
	if !closed {
		d.undelivered.add(room, count)
	}
	d.mu.Unlock()
	if closed {
		d.log.Warn("undelivered notice counted after the session stopped, not reported", keyGateway, room.Kind())
		return
	}
	d.signalUndelivered()
}

func (d *Delivery) countReleasedDrop(count int) {
	if count == 0 {
		return
	}
	if survivor, ok := d.needs.Audience.First(); ok {
		d.countUndelivered(survivor, count)
		return
	}
	d.countStranded(count)
}

func (d *Delivery) countStranded(count int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		d.log.Warn("text dropped after the session stopped with no gateway left, not reported")
		return
	}
	d.stranded += count
}

func (d *Delivery) signalUndelivered() {
	select {
	case d.undeliveredSignal <- struct{}{}:
	default:
	}
}

func (d *Delivery) reportUndelivered(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.undeliveredSignal:
			d.flushUndelivered(ctx)
		}
	}
}

func (d *Delivery) flushUndelivered(ctx context.Context) {
	d.mu.Lock()
	pending := d.undelivered
	d.undelivered = make(tally)
	d.mu.Unlock()
	d.restoreRefused(d.sendReports(ctx, pending.reports(undeliveredEvent)))
}

func (d *Delivery) restoreRefused(refused []report) {
	if len(refused) == 0 {
		return
	}
	d.mu.Lock()
	closed := d.closed
	if !closed {
		for index := range refused {
			d.undelivered.add(refused[index].room, refused[index].count)
		}
	}
	d.mu.Unlock()
	if closed {
		d.logRefused(refused)
	}
}
