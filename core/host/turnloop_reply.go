package host

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func (d *sessionDriver) completeTurn(ctx context.Context, event contracts.Event, turnStart time.Time, live int, files outbox.Frame) {
	d.exportTurn(ctx, exportOutcome(event.Outcome), event)
	d.turnReading = contextReading(live, event)
	event.Cost = estimateTurnCost(event.Cost, priceableTokens{
		uncachedInput: event.TokensIn,
		output:        event.Tokens,
		cacheRead:     event.CacheRead,
		cacheWrite:    event.CacheCreate,
	}, d.modelNow().rates)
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
		shown := d.withElsewhereNotice(event, files)
		d.tapEvent(d.stamp(shown))
		return shown
	}
	shown := d.withUnsentFiles(event, files, d.carriesFiles())
	d.tapEvent(d.stamp(shown))
	d.eachGatewayFor(deliveryClassOf(event), func(index int, gateway contracts.GatewaySet) {
		sender, canSend := d.fileSenders[gateway.Gateway.Manifest().Kind]
		reply := d.gatewayReply(event, files, canSend)
		if d.quiet.holdsEvent(event) || (hostText && d.quiet.active()) {
			d.holdAndEmitState(ctx, relayedEvent{index: index, gateway: gateway, event: reply})
		} else {
			d.emitToGateway(ctx, index, gateway, d.stamp(reply))
		}
		if canSend {
			d.sendReplyFiles(ctx, index, gateway, sender, files.Files)
		}
	})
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
	for _, gateway := range d.boundGateways() {
		if _, ok := d.fileSenders[gateway.Gateway.Manifest().Kind]; ok {
			return true
		}
	}
	return false
}

func (d *sessionDriver) deliverReply(ctx context.Context, event contracts.Event, files outbox.Frame) contracts.Event {
	return d.fanOutReply(ctx, event, d.revet(files), false)
}

func (d *sessionDriver) revet(files outbox.Frame) outbox.Frame {
	if len(files.Files) == 0 {
		return files
	}
	accepted, refusals := outbox.Vet(files.Dir, files.Files, d.outboundMaxBytes)
	for _, refusal := range refusals {
		slog.Warn("outbound file refused at delivery, not sent", "file", refusal.Name, "err", refusal.Cause)
		files.Refused = append(files.Refused, refusal.Name)
	}
	files.Files = accepted
	return files
}

func (d *sessionDriver) gatewayReply(event contracts.Event, files outbox.Frame, canSend bool) contracts.Event {
	if d.quiet.active() && len(d.unsentNotices(files, canSend)) > 0 {
		return event
	}
	return d.withUnsentFiles(event, files, canSend)
}

func (d *sessionDriver) unsentNotices(files outbox.Frame, canSend bool) []string {
	var notices []string
	if len(files.Refused) > 0 {
		notices = append(notices, d.hostText(clitext.OutboundRefused, map[string]any{clitext.ParamNames: d.noticeNames(files.Refused)}))
	}
	if !canSend && len(files.Files) > 0 {
		notices = append(notices, d.hostText(clitext.OutboundUnsent, map[string]any{clitext.ParamNames: d.noticeNames(fileNames(files.Files))}))
	}
	return notices
}

func (d *sessionDriver) withUnsentFiles(event contracts.Event, files outbox.Frame, canSend bool) contracts.Event {
	notices := d.unsentNotices(files, canSend)
	if len(notices) == 0 {
		return event
	}
	event.Text = strings.TrimSpace(strings.Join(append([]string{event.Text}, notices...), "\n\n"))
	return event
}

func (d *sessionDriver) withElsewhereNotice(event contracts.Event, files outbox.Frame) contracts.Event {
	names := frameNames(files)
	if len(names) == 0 {
		return event
	}
	notice := d.hostText(clitext.OutboundElsewhere, map[string]any{clitext.ParamNames: d.noticeNames(names)})
	event.Text = strings.TrimSpace(event.Text + "\n\n" + notice)
	return event
}
