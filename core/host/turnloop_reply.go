package host

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
	d.observeCalls(event)
	shown := d.voice.Reply(ctx, event, files)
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

func (d *sessionDriver) observeCalls(event contracts.Event) {
	if _, _, err := d.calls.Apply(event); errors.Is(err, timeline.ErrFull) {
		slog.Warn("turn tool calls past the bound are not kept", "bound", timeline.MaxCalls)
	}
}
