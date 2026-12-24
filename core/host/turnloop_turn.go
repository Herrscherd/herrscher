package host

import (
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/probewire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func (d *sessionDriver) pump(ctx context.Context) {
	defer func() {
		d.retryRemovals()
		d.abandonDrained(ctx, d.queue.drain())
	}()
	if !d.startReader(ctx) {
		return
	}
	d.flushDrops(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.drops.wakeup():
			d.flushDrops(ctx)
		case relay := <-d.relays:
			if ctx.Err() != nil {
				d.countAfterStop(ctx, relay.index, relay.gateway, unreadCount(relay))
				continue
			}
			d.relayEvent(ctx, relay)
		case <-d.queue.wakeup():
			item, ok := d.nextQueued()
			if ok && !d.handleQueued(ctx, item) {
				d.retireUnstarted(ctx, item)
				return
			}
		}
	}
}

func (d *sessionDriver) flushDrops(ctx context.Context) {
	drops := d.drops.take()
	for index := range drops {
		d.fanOut(ctx, d.discardNotice(drops[index]))
		d.abandonItem(ctx, drops[index].item)
	}
}

func (d *sessionDriver) startReader(ctx context.Context) bool {
	if err := d.startDemux(ctx); err != nil {
		slog.Error("the bridge reader cannot start", "err", err)
		return false
	}
	return true
}

func (d *sessionDriver) handleQueued(ctx context.Context, item queued) bool {
	if !d.enterTurn(ctx) {
		return false
	}
	if item.ev.T == eventwire.EventCompactNow {
		d.runCompactNow(ctx, d.takeCompactInstruction())
		d.releaseTurn()
		return true
	}
	if d.supersededResume(item) {
		d.discard(item, clitext.TurnParkInterrupted, discardInterrupted)
		d.releaseTurn()
		return true
	}
	if d.abandonedByInterrupt(item) {
		d.abandonUnstarted(ctx, item)
		d.releaseTurn()
		return true
	}
	event, guard, ok := d.prepareTurn(ctx, item)
	if !ok {
		d.releaseTurn()
		return true
	}
	item.read.settle()
	d.turnReading = 0
	d.calls = timeline.Recorder{}
	d.runTurn(ctx, event, guard)
	d.activeTurnID = ""
	d.pickTurnID = ""
	d.closeTurn()
	d.maybeAutoCompact(ctx)
	d.releaseTurn()
	return true
}

func (d *sessionDriver) abandonedByInterrupt(item queued) bool {
	return item.ev.T == eventwire.EventInput && !isOrchestratedTurn(item.ev) && item.interrupts != d.interrupts.Load()
}

func (d *sessionDriver) enterTurn(ctx context.Context) bool {
	select {
	case d.turn <- struct{}{}:
		d.running.Store(true)
		if d.renewLease != nil {
			d.renewLease(d.name)
		}
		return true
	case <-ctx.Done():
		return false
	}
}

func (d *sessionDriver) claimTurn() bool {
	select {
	case d.turn <- struct{}{}:
		return true
	default:
		return false
	}
}

func (d *sessionDriver) releaseTurn() {
	d.running.Store(false)
	<-d.turn
}

func (d *sessionDriver) releaseClaim() {
	<-d.turn
}

func (d *sessionDriver) inTurn() bool {
	return d.running.Load()
}

func (d *sessionDriver) prepareTurn(ctx context.Context, item queued) (contracts.Event, tokenGuard, bool) {
	event := item.ev
	d.saidElsewhere = event.T == eventwire.EventInput && outsideBoundGateways(item.origin, d.boundGateways())
	if event.T != eventwire.EventInput {
		event.SessionIncarnation = ""
		event.TurnID = ""
		if event.T == eventwire.EventPick {
			d.pickTurnID = newTurnID()
			event.TurnID = d.pickTurnID
		}
		event.Agent = ""
		d.activeTurnID = ""
		return event, tokenGuard{}, true
	}
	if !d.accessKept() {
		d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(clitext.TurnMemberLeft, map[string]any{clitext.ParamName: d.name})})
		d.abandonUnstarted(ctx, item)
		return event, tokenGuard{}, false
	}
	verdict := d.gate.Check(d.name)
	if verdict.Reason != 0 {
		d.refuseTurn(ctx, item, verdict.Reason)
		return event, tokenGuard{}, false
	}
	if outcome := d.awaitSignIns(ctx); outcome != signInReady {
		d.abandonUnstarted(ctx, item)
		return event, tokenGuard{}, false
	}
	if !d.settleParked(item) {
		d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(clitext.TurnParkStoreFailed, nil)})
		return event, tokenGuard{}, false
	}
	if event.TurnID == "" {
		event.TurnID = newTurnID()
	}
	event.SessionIncarnation = d.incarnation
	event.Agent = d.agent
	d.activeTurnID = event.TurnID
	d.openTurn(time.Now().UTC())
	if d.sink.TurnOpened != nil {
		d.sink.TurnOpened(event.TurnID)
	}
	if d.sink.Checkpoint != nil {
		d.sink.Checkpoint(event.TurnID, event.Text)
	}
	obs.LogCleanup(d.recordEntry("user", event.Origin, item.exchange, event.Text, event.Text, 0, turnUsage{}))
	human := contracts.Event{T: eventwire.EventHuman, Who: event.Who, Origin: event.Origin, Text: event.Text, Delegated: event.Delegated}
	if item.exchange.sentBySession() {
		d.tapEvent(d.stamp(human))
	} else {
		d.fanOut(ctx, human)
	}
	return event, tokenGuard{headroom: verdict.Headroom, capped: verdict.Capped}, true
}

func (d *sessionDriver) runTurn(ctx context.Context, event contracts.Event, guard tokenGuard) {
	if d.telemetry.Enabled() {
		d.turnSpan = d.openTurnSpan()
	}
	select {
	case <-d.hangup:
	default:
	}
	if !d.announceLanguage(ctx) || !d.sendToBridge(ctx, event) {
		d.abandon(ctx, event)
		return
	}
	if !d.awaitTurn(ctx, guard) {
		d.abandon(ctx, event)
	}
}

func (d *sessionDriver) sendToBridge(ctx context.Context, event contracts.Event) bool {
	select {
	case d.toBridge <- event:
		return true
	case <-d.hangup:
		return false
	case <-ctx.Done():
		return false
	}
}

func (d *sessionDriver) abandon(ctx context.Context, event contracts.Event) {
	d.exportTurn(ctx, otelexport.OutcomeAbandoned, contracts.Event{})
	if event.T != eventwire.EventInput {
		return
	}
	if ctx.Err() == nil && d.recordInterruption() == nil {
		d.settleTurn()
	}
	d.fanOut(ctx, contracts.Event{T: eventwire.EventAbandoned})
}

func (d *sessionDriver) settleTurn() {
	if d.sink.TurnSettled != nil {
		d.sink.TurnSettled(d.currentTurnID())
	}
}

func (d *sessionDriver) awaitTurn(ctx context.Context, guard tokenGuard) bool {
	d.metrics.TurnStarted()
	turnStart := time.Now()
	live := 0
	var files outbox.Frame
	defer func() { d.removeTurnFiles(files) }()
	for {
		select {
		case <-ctx.Done():
			d.metrics.TurnAbandoned()
			return false
		case <-d.hangup:
			d.metrics.TurnAbandoned()
			return false
		case event, ok := <-d.inbox:
			if !ok {
				d.metrics.TurnAbandoned()
				return false
			}
			if event.T == outbox.EventFiles {
				files = d.replaceTurnFiles(files, event)
				continue
			}
			if event.T == eventwire.EventReply && event.Done {
				d.completeTurn(ctx, d.settleRecalls(event), turnStart, live, files)
				return true
			}
			live = d.relayTurnEvent(ctx, &guard, event, live)
		}
	}
}

func (d *sessionDriver) settleRecalls(event contracts.Event) contracts.Event {
	d.recalls.Observe(event)
	event.Injected = memory.WithoutKeys(event.Injected)
	return event
}

func (d *sessionDriver) relayTurnEvent(ctx context.Context, guard *tokenGuard, event contracts.Event, live int) int {
	if historywire.IsFrame(event.T) || probewire.IsFrame(event.T) {
		return live
	}
	if event.T == eventwire.EventBackendNotice {
		d.notifyBackendNotice(ctx, event)
		return live
	}
	d.fanOut(ctx, event)
	if n := promptSize(event); n > 0 {
		live = n
	}
	d.enforceTokenGuard(ctx, guard, event)
	return live
}
