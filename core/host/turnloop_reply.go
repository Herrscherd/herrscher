package host

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func (d *sessionDriver) completeTurn(ctx context.Context, event contracts.Event, turnStart time.Time, live int, files outbox.Frame) {
	d.exportTurn(ctx, exportOutcome(event.Outcome), event)
	d.compaction.Measured(contextReading(live, event))
	event.Cost = d.modelNow().Rates.CostOfTurn(event)
	if event.Outcome != contracts.TurnInterrupted && d.sink.TurnFinished != nil {
		d.sink.TurnFinished(d.currentTurnID(), event.Resume)
	} else if d.sink.Resume != nil && event.Resume != "" {
		d.sink.Resume(event.Resume)
	}
	if event.Outcome == contracts.TurnInterrupted && d.sink.TurnInterrupted != nil {
		d.sink.TurnInterrupted(d.currentTurnID())
	}
	shown := d.deliverReply(ctx, event, files)
	if d.sink.Project != nil && event.Project != "" {
		d.sink.Project(event.Project)
	}
	d.recordUsage(ctx, event)
	if d.recordTurnTrace(event, shown, turnStart, live) {
		d.settleTurn()
	}
	d.deliverPendingReply(d.currentTurnID(), event.Text)
	d.metrics.TurnCompleted()
	if verdict := d.gate.Check(d.name); verdict.Reason != 0 {
		d.emitPaused(ctx, verdict.Reason)
	}
}

func (d *sessionDriver) recordTurnTrace(event, shown contracts.Event, turnStart time.Time, live int) bool {
	err := d.recordEntry("assistant", "", exchange{}, event.Text, shown.Text, event.Cost, turnUsage{
		InTokens:    event.TokensIn,
		OutTokens:   event.Tokens,
		CacheRead:   event.CacheRead,
		CacheCreate: event.CacheCreate,
		DurMs:       int(time.Since(turnStart).Milliseconds()),
		CtxTokens:   contextReading(live, event),
		Tools:       d.calls.Calls(),
		Injected:    event.Injected,
	})
	if err != nil {
		return false
	}
	if event.Outcome != contracts.TurnInterrupted {
		return true
	}
	return d.recordInterruption() == nil
}

func exportOutcome(outcome contracts.TurnOutcome) otelexport.Outcome {
	switch outcome {
	case contracts.TurnFailed:
		return otelexport.OutcomeFailed
	case contracts.TurnInterrupted:
		return otelexport.OutcomeInterrupted
	}
	return otelexport.OutcomeCompleted
}

func (d *sessionDriver) deliverPendingReply(turnID, text string) {
	d.seenMu.Lock()
	defer d.seenMu.Unlock()
	if d.pendingReply != nil && d.pendingReply.turnID == turnID {
		d.pendingReply.reply <- text
		d.pendingReply = nil
	}
}

func (d *sessionDriver) fanOut(ctx context.Context, event contracts.Event) {
	d.fanOutReply(ctx, event, outbox.Frame{}, false)
}

func (d *sessionDriver) fanOutHost(ctx context.Context, event contracts.Event) {
	d.fanOutReply(ctx, event, outbox.Frame{}, true)
}

func (d *sessionDriver) fanOutNotice(ctx context.Context, notice contracts.Notice) {
	d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Notice: &notice})
}

func (d *sessionDriver) fanOutReply(ctx context.Context, event contracts.Event, files outbox.Frame, hostText bool) contracts.Event {
	if d.saidElsewhere {
		shown := outfiles.Under(event, d.fileNotices().Elsewhere(files))
		d.tapEvent(d.stamp(shown))
		return shown
	}
	shown := outfiles.Under(event, d.fileNotices().Missing(files, d.carriesFiles()))
	d.tapEvent(d.stamp(shown))
	for _, room := range d.audience.Rooms(audience.ClassOf(event)) {
		sender, canSend := d.fileSenders[room.Kind()]
		reply := d.gatewayReply(event, files, canSend)
		if d.quiet.HoldsEvent(event) || (hostText && d.quiet.Active()) {
			d.delivery.Hold(ctx, room, reply)
		} else {
			d.delivery.Emit(ctx, room, reply)
		}
		if canSend {
			d.sendReplyFiles(ctx, room, sender, files.Files)
		}
	}
	return shown
}

func (d *sessionDriver) tapEvent(event contracts.Event) {
	d.observeCalls(event)
	if d.emitTap != nil {
		d.emitTap(event)
	}
}

func (d *sessionDriver) observeCalls(event contracts.Event) {
	if _, _, err := d.calls.Apply(event); errors.Is(err, timeline.ErrFull) {
		slog.Warn("turn tool calls past the bound are not kept", "bound", timeline.MaxCalls)
	}
}

func (d *sessionDriver) carriesFiles() bool {
	for _, room := range d.audience.Rooms(audience.Reply) {
		if _, ok := d.fileSenders[room.Kind()]; ok {
			return true
		}
	}
	return false
}

func (d *sessionDriver) deliverReply(ctx context.Context, event contracts.Event, files outbox.Frame) contracts.Event {
	return d.fanOutReply(ctx, event, d.files.Vet(files), false)
}

func (d *sessionDriver) gatewayReply(event contracts.Event, files outbox.Frame, canSend bool) contracts.Event {
	missing := d.fileNotices().Missing(files, canSend)
	if len(missing) > 0 && d.quiet.Active() {
		return event
	}
	return outfiles.Under(event, missing)
}
