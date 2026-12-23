package host

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const maxHeldTexts = 256

const releaseSendWait = 10 * time.Second

const atStopEmitWait = 2 * time.Second

type heldLoss struct {
	gateway contracts.GatewaySet
	count   int
}

type heldItem struct {
	index    int
	gateway  contracts.GatewaySet
	relay    *relayedEvent
	delivery *noticeDelivery
}

type heldTexts struct {
	mu       sync.Mutex
	items    []heldItem
	lost     map[int]*heldLoss
	armed    bool
	stopped  bool
	closed   bool
	done     chan struct{}
	lifetime sync.Once
	deadline func() <-chan time.Time
	wg       sync.WaitGroup
	cut      map[int]*heldLoss

	undelivered       map[int]*heldLoss
	undeliveredSignal chan struct{}
	stranded          int
	inFlight          map[int]bool
}

type report struct {
	index   int
	gateway contracts.GatewaySet
	event   contracts.Event
	count   int
}

func (d *sessionDriver) setHeldLifetime(ctx context.Context) {
	d.held.lifetime.Do(func() {
		context.AfterFunc(ctx, func() { close(d.held.done) })
	})
}

func (d *sessionDriver) heldDone() <-chan struct{} {
	return d.held.done
}

func (d *sessionDriver) releaseDeadline() <-chan time.Time {
	d.held.mu.Lock()
	deadline := d.held.deadline
	d.held.mu.Unlock()
	if deadline != nil {
		return deadline()
	}
	return time.After(releaseSendWait)
}

func (d *sessionDriver) heldRelay(ctx context.Context, relay relayedEvent) bool {
	if !d.quiet.holdsEvent(relay.event) && (relay.notice == nil || !d.quiet.holds(*relay.notice, false)) {
		return false
	}
	d.holdAndEmitState(ctx, relay)
	return true
}

func (d *sessionDriver) holdAndEmitState(ctx context.Context, relay relayedEvent) {
	d.holdRelay(ctx, relay)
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

func (d *sessionDriver) holdRelay(ctx context.Context, relay relayedEvent) {
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.noticeLog.Warn("held event arrived after the session stopped, not sent", keySession, d.name, "event", relay.event.T)
		d.countAfterStop(ctx, relay.index, relay.gateway, unreadCount(relay))
		return
	}
	if d.held.stopped {
		d.recordCutLocked(relay.index, relay.gateway, 1)
		d.held.mu.Unlock()
		return
	}
	if len(d.held.items) >= maxHeldTexts {
		d.recordLossLocked(relay.index, relay.gateway)
		d.held.mu.Unlock()
		d.noticeLog.Warn("held text counted as lost, the quiet window holds too many", keySession, d.name, "event", relay.event.T)
		return
	}
	d.held.items = append(d.held.items, heldItem{index: relay.index, gateway: relay.gateway, relay: &relay})
	d.armReleaseLocked()
	d.held.mu.Unlock()
}

func (d *sessionDriver) holdNotice(ctx context.Context, delivery noticeDelivery) {
	d.held.mu.Lock()
	if d.held.closed {
		d.held.mu.Unlock()
		d.noticeLog.Warn("held notice arrived after the session stopped, not sent", keySession, d.name, "code", delivery.notice.Code)
		d.countAfterStop(ctx, delivery.index, delivery.gateway, 1)
		return
	}
	if d.held.stopped {
		d.recordCutLocked(delivery.index, delivery.gateway, 1)
		d.held.mu.Unlock()
		return
	}
	if len(d.held.items) >= maxHeldTexts {
		d.recordLossLocked(delivery.index, delivery.gateway)
		d.held.mu.Unlock()
		d.noticeLog.Warn("held notice counted as lost, the quiet window holds too many", keySession, d.name, "code", delivery.notice.Code)
		return
	}
	d.held.items = append(d.held.items, heldItem{index: delivery.index, gateway: delivery.gateway, delivery: &delivery})
	d.armReleaseLocked()
	d.held.mu.Unlock()
}

func (d *sessionDriver) recordCutLocked(index int, gateway contracts.GatewaySet, count int) {
	if d.held.cut == nil {
		d.held.cut = make(map[int]*heldLoss)
	}
	addCount(d.held.cut, index, gateway, count)
}

func (d *sessionDriver) recordCut(index int, gateway contracts.GatewaySet, count int) {
	if count == 0 {
		return
	}
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	d.recordCutLocked(index, gateway, count)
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

func (d *sessionDriver) stopHeld(ctx context.Context) {
	d.held.mu.Lock()
	d.held.stopped = true
	d.held.mu.Unlock()
	d.held.wg.Wait()
	d.held.mu.Lock()
	d.held.closed = true
	d.held.mu.Unlock()
	d.countUnread()
	d.held.mu.Lock()
	losses := make(map[int]*heldLoss)
	for index := range d.held.items {
		addLoss(losses, d.held.items[index].index, d.held.items[index].gateway)
	}
	for index, loss := range d.held.lost {
		addCount(losses, index, loss.gateway, loss.count)
	}
	for index, loss := range d.held.cut {
		addCount(losses, index, loss.gateway, loss.count)
	}
	undelivered := d.held.undelivered
	stranded := d.held.stranded
	d.held.items, d.held.lost, d.held.cut, d.held.undelivered, d.held.stranded = nil, nil, nil, nil, 0
	d.held.mu.Unlock()
	if stranded > 0 {
		d.noticeLog.Warn("texts dropped with no gateway left, not reported", keySession, d.name, "count", stranded)
	}
	reports := make([]report, 0, len(losses)+len(undelivered))
	for index, loss := range losses {
		reports = append(reports, report{index: index, gateway: loss.gateway, event: heldLossEvent(loss.count), count: loss.count})
	}
	for index, loss := range undelivered {
		reports = append(reports, report{index: index, gateway: loss.gateway, event: undeliveredEvent(loss.count), count: loss.count})
	}
	d.logRefused(d.emitReports(ctx, reports))
}

func (d *sessionDriver) queueRelay(relay relayedEvent) (bool, bool) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.held.closed {
		return false, true
	}
	select {
	case d.relays <- relay:
		return true, false
	default:
		return false, false
	}
}

func (d *sessionDriver) offerNotice(delivery noticeDelivery) (bool, bool) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.held.closed {
		return false, true
	}
	select {
	case d.notices <- delivery:
		return true, false
	default:
		return false, false
	}
}

func (d *sessionDriver) countAfterStop(ctx context.Context, index int, gateway contracts.GatewaySet, count int) {
	if count == 0 || gateway.Gateway == nil {
		return
	}
	d.emitLoss(ctx, index, gateway, count)
}

func (d *sessionDriver) countUnread() {
	for drained := false; !drained; {
		select {
		case relay := <-d.relays:
			d.recordCut(relay.index, relay.gateway, unreadCount(relay))
		default:
			drained = true
		}
	}
	for drained := false; !drained; {
		select {
		case delivery := <-d.notices:
			d.recordCut(delivery.index, delivery.gateway, 1)
		default:
			drained = true
		}
	}
}

func unreadCount(relay relayedEvent) int {
	if relay.lost > 0 {
		return relay.lost
	}
	if relay.released || relay.notice != nil || displaysOrApplies(relay.event) {
		return 1
	}
	return 0
}

func (d *sessionDriver) emitLoss(ctx context.Context, index int, gateway contracts.GatewaySet, count int) {
	d.logRefused(d.emitReports(ctx, []report{{index: index, gateway: gateway, event: heldLossEvent(count), count: count}}))
}

type flight struct {
	index     int
	gateway   contracts.GatewaySet
	remaining int
}

func (d *sessionDriver) emitReports(ctx context.Context, reports []report) []report {
	batches := make(map[int][]int)
	for index := range reports {
		item := &reports[index]
		if item.gateway.Gateway == nil {
			d.noticeLog.Warn("report not sent, no gateway to tell", keySession, d.name, "code", item.event.Notice.Code)
			continue
		}
		item.event = d.stamp(item.event)
		batches[item.index] = append(batches[item.index], index)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), atStopEmitWait)
	defer cancel()
	var refused []report
	var flights sync.WaitGroup
	var started []*flight
	for _, index := range slices.Sorted(maps.Keys(batches)) {
		members := batches[index]
		if !d.beginEmit(index) {
			for _, member := range members {
				refused = append(refused, reports[member])
			}
			continue
		}
		flying := &flight{index: index, gateway: reports[members[0]].gateway}
		items := make([]report, 0, len(members))
		for _, member := range members {
			items = append(items, reports[member])
			flying.remaining += reports[member].count
		}
		started = append(started, flying)
		flights.Add(1)
		go func() {
			defer flights.Done()
			d.emitFlight(ctx, flying, items)
		}()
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

func (d *sessionDriver) emitFlight(ctx context.Context, flying *flight, items []report) {
	defer d.endEmit(flying.index)
	for index := range items {
		if ctx.Err() != nil {
			return
		}
		item := &items[index]
		d.emitToGateway(ctx, item.index, item.gateway, item.event)
		d.settle(flying, item.count)
	}
}

func (d *sessionDriver) settle(flying *flight, count int) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	flying.remaining -= count
}

func (d *sessionDriver) logUnfinished(started []*flight) {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	for _, flying := range started {
		if flying.remaining > 0 {
			d.noticeLog.Warn("reports not confirmed by the gateway within the delay, not retried", keySession, d.name, "gateway", flying.gateway.Gateway.Manifest().Kind, "count", flying.remaining)
		}
	}
}

func (d *sessionDriver) logRefused(refused []report) {
	counts := make(map[int]*heldLoss)
	for index := range refused {
		addCount(counts, refused[index].index, refused[index].gateway, refused[index].count)
	}
	for _, loss := range counts {
		d.noticeLog.Warn("reports not sent, the previous report is still with the gateway", keySession, d.name, "gateway", loss.gateway.Gateway.Manifest().Kind, "count", loss.count)
	}
}

func (d *sessionDriver) beginEmit(index int) bool {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.held.inFlight[index] {
		return false
	}
	if d.held.inFlight == nil {
		d.held.inFlight = make(map[int]bool)
	}
	d.held.inFlight[index] = true
	return true
}

func (d *sessionDriver) endEmit(index int) {
	d.held.mu.Lock()
	delete(d.held.inFlight, index)
	d.held.mu.Unlock()
	select {
	case d.held.undeliveredSignal <- struct{}{}:
	default:
	}
}

func addCount(losses map[int]*heldLoss, index int, gateway contracts.GatewaySet, count int) {
	loss := losses[index]
	if loss == nil {
		loss = &heldLoss{gateway: gateway}
		losses[index] = loss
	}
	loss.count += count
}

func (d *sessionDriver) goRelease(run func()) {
	d.held.wg.Add(1)
	go func() {
		defer d.held.wg.Done()
		run()
	}()
}

func (d *sessionDriver) releaseHeld() {
	d.held.mu.Lock()
	defer d.held.mu.Unlock()
	if d.held.stopped {
		d.noticeLog.Warn("held texts not released, the session stopped", keySession, d.name)
		return
	}
	items, lost, done := d.held.items, d.held.lost, d.held.done
	d.held.items, d.held.lost, d.held.armed = nil, nil, false
	groups := make(map[int][]heldItem)
	for index := range items {
		groups[items[index].index] = append(groups[items[index].index], items[index])
	}
	prior := make(map[int]*heldLoss, len(lost))
	for index, loss := range lost {
		prior[index] = &heldLoss{gateway: loss.gateway, count: loss.count}
	}
	for index, group := range groups {
		loss := prior[index]
		delete(prior, index)
		d.goRelease(func() { d.releaseGateway(done, group, loss) })
	}
	for index, loss := range prior {
		d.goRelease(func() { d.reportLoss(done, index, loss.gateway, loss.count) })
	}
}

func (d *sessionDriver) releaseGateway(done <-chan struct{}, group []heldItem, prior *heldLoss) {
	deadline := d.releaseDeadline()
	losses := make(map[int]*heldLoss)
	if prior != nil {
		losses[group[0].index] = &heldLoss{gateway: group[0].gateway, count: prior.count}
	}
	cut := false
	for index := range group {
		if cut {
			addLoss(losses, group[index].index, group[index].gateway)
			continue
		}
		if !d.sendHeld(group[index], deadline, done) {
			cut = true
			addLoss(losses, group[index].index, group[index].gateway)
		}
	}
	for index, loss := range losses {
		d.reportLoss(done, index, loss.gateway, loss.count)
	}
}

func (d *sessionDriver) sendHeld(item heldItem, deadline <-chan time.Time, done <-chan struct{}) bool {
	select {
	case <-deadline:
		return false
	default:
	}
	if item.relay != nil {
		relay := *item.relay
		relay.released = true
		select {
		case d.relays <- relay:
			return true
		case <-deadline:
			return false
		case <-done:
			return false
		}
	}
	delivery := *item.delivery
	delivery.released = true
	select {
	case d.notices <- delivery:
		return true
	case <-deadline:
		return false
	case <-done:
		return false
	}
}

func (d *sessionDriver) reportLoss(done <-chan struct{}, index int, gateway contracts.GatewaySet, count int) {
	report := relayedEvent{index: index, gateway: gateway, released: true, bypassElsewhere: true, lost: count}
	select {
	case d.relays <- report:
	case <-done:
		d.held.mu.Lock()
		if d.held.cut == nil {
			d.held.cut = make(map[int]*heldLoss)
		}
		addCount(d.held.cut, index, gateway, count)
		d.held.mu.Unlock()
	}
}

func heldLossEvent(count int) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Notice: &contracts.Notice{Code: contracts.CodeHeldNoticesLost, Args: []contracts.Arg{contracts.Count(count)}}}
}
