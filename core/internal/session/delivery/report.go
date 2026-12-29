package delivery

import (
	"context"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const reportWait = 2 * time.Second

type report struct {
	room  audience.Room
	event contracts.Event
	count int
}

type flight struct {
	room      audience.Room
	reports   []report
	remaining atomic.Int64
}

func newFlight(reports []report) *flight {
	flying := &flight{room: reports[0].room, reports: reports}
	for index := range reports {
		flying.remaining.Add(int64(reports[index].count))
	}
	return flying
}

func (d *Delivery) sendReports(ctx context.Context, reports []report) []report {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reportWait)
	defer cancel()
	batches := d.batchByRoom(reports)
	var refused []report
	var flights sync.WaitGroup
	var started []*flight
	for _, place := range slices.Sorted(maps.Keys(batches)) {
		if !d.takeOff(place) {
			refused = append(refused, batches[place]...)
			continue
		}
		flying := newFlight(batches[place])
		started = append(started, flying)
		flights.Go(func() { d.fly(ctx, flying) })
	}
	finished := make(chan struct{})
	go func() {
		flights.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-ctx.Done():
		d.logUnfinished(started)
	}
	return refused
}

func (d *Delivery) batchByRoom(reports []report) map[int][]report {
	batches := make(map[int][]report)
	for index := range reports {
		item := reports[index]
		if item.room.Gateway == nil {
			notice, _ := timeline.NoticeOf(item.event.Body)
			d.log.Warn("report not sent, no gateway to tell", keyCode, notice.Code)
			continue
		}
		item.event = d.needs.Stamp(item.event)
		batches[item.room.Place] = append(batches[item.room.Place], item)
	}
	return batches
}

func (d *Delivery) fly(ctx context.Context, flying *flight) {
	defer d.land(flying.room.Place)
	for index := range flying.reports {
		if ctx.Err() != nil {
			return
		}
		item := &flying.reports[index]
		d.emitStamped(ctx, item.room, item.event)
		flying.remaining.Add(-int64(item.count))
	}
}

func (d *Delivery) takeOff(place int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inFlight[place] {
		return false
	}
	d.inFlight[place] = true
	return true
}

func (d *Delivery) land(place int) {
	d.mu.Lock()
	delete(d.inFlight, place)
	d.mu.Unlock()
	d.signalUndelivered()
}

func (d *Delivery) logUnfinished(started []*flight) {
	for _, flying := range started {
		if remaining := flying.remaining.Load(); remaining > 0 {
			d.log.Warn("reports not confirmed by the gateway within the delay, not retried", keyGateway, flying.room.Kind(), keyCount, remaining)
		}
	}
}

func (d *Delivery) logRefused(refused []report) {
	counts := make(tally)
	for index := range refused {
		counts.add(refused[index].room, refused[index].count)
	}
	for _, known := range counts {
		d.log.Warn("reports not sent, the previous report is still with the gateway", keyGateway, known.room.Kind(), keyCount, known.count)
	}
}

func (d *Delivery) countAfterStop(ctx context.Context, room audience.Room, count int) {
	if count == 0 || room.Gateway == nil {
		return
	}
	d.logRefused(d.sendReports(ctx, []report{{room: room, event: heldLossEvent(count), count: count}}))
}
