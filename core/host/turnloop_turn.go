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
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func (d *sessionDriver) pump(ctx context.Context) {
	defer d.backlog.Close(ctx)
	if !d.startReader(ctx) {
		return
	}
	d.backlog.FlushDropped(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.backlog.Dropped():
			d.backlog.FlushDropped(ctx)
		case relay := <-d.delivery.Relays():
			d.delivery.Show(ctx, relay, d.voice.Elsewhere())
		case <-d.backlog.Wakeup():
			item, ok := d.backlog.Next()
			if ok && !d.handleQueued(ctx, item) {
				d.backlog.Unstarted(ctx, item)
				return
			}
		}
	}
}

func (d *sessionDriver) startReader(ctx context.Context) bool {
	if err := d.link.Start(ctx); err != nil {
		slog.Error("the bridge reader cannot start", "err", err)
		return false
	}
	return true
}

func (d *sessionDriver) handleQueued(ctx context.Context, item backlog.Item) bool {
	if !d.enterTurn(ctx) {
		return false
	}
	if item.Event.T == eventwire.EventCompactNow {
		d.compaction.Manual(ctx)
		d.releaseTurn()
		return true
	}
	if d.backlog.DropInterrupted(ctx, item) {
		d.releaseTurn()
		return true
	}
	event, guard, ok := d.prepareTurn(ctx, item)
	if !ok {
		d.releaseTurn()
		return true
	}
	item.Read.Settle()
	d.compaction.Measured(0)
	d.runTurn(ctx, event, guard)
	d.signature.Clear()
	d.closeTurn()
	d.compaction.Automatic(ctx)
	d.releaseTurn()
	return true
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

func (d *sessionDriver) prepareTurn(ctx context.Context, item backlog.Item) (contracts.Event, tokenGuard, bool) {
	event := item.Event
	if event.T != eventwire.EventInput {
		d.voice.Answer(contracts.Conversation{})
		event.SessionIncarnation = ""
		event.TurnID = ""
		if event.T == eventwire.EventPick {
			event.TurnID = newTurnID()
		}
		event.Agent = ""
		d.signature.Pick(event.TurnID)
		d.recorded = d.book.Pick(event.TurnID)
		return event, tokenGuard{}, true
	}
	d.voice.Answer(item.Origin)
	if !d.accessKept() {
		d.voice.Show(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.tongue.Text(clitext.TurnMemberLeft, map[string]any{clitext.ParamName: d.name})})
		d.backlog.Abandon(ctx, item)
		return event, tokenGuard{}, false
	}
	verdict := d.gate.Check(d.name)
	if verdict.Reason != 0 {
		d.emitPaused(ctx, verdict.Reason)
		d.backlog.RefuseTurn(ctx, item, verdict.Reason)
		return event, tokenGuard{}, false
	}
	if outcome := d.signIns.Await(ctx); outcome != signinwait.Ready {
		d.backlog.Abandon(ctx, item)
		return event, tokenGuard{}, false
	}
	if !d.backlog.Accept(ctx, item) {
		return event, tokenGuard{}, false
	}
	if event.TurnID == "" {
		event.TurnID = newTurnID()
	}
	d.signature.Open(event.TurnID)
	event = d.signature.Sign(event)
	d.openTurn(time.Now().UTC())
	d.recorded = d.book.Open(ctx, record.Prompt{TurnID: event.TurnID, Origin: event.Origin, Exchange: item.Exchange, Text: event.Text})
	human := contracts.Event{T: eventwire.EventHuman, Who: event.Who, Origin: event.Origin, Text: event.Text, Delegated: event.Delegated}
	if item.Exchange.FromSession() {
		d.voice.Publish(human)
	} else {
		d.voice.Show(ctx, human)
	}
	return event, tokenGuard{headroom: verdict.Headroom, capped: verdict.Capped}, true
}

func (d *sessionDriver) runTurn(ctx context.Context, event contracts.Event, guard tokenGuard) {
	d.recorded.Begin()
	d.link.ForgetHangUp()
	if !d.tellAgentLanguage(ctx) || !d.link.Send(ctx, event) {
		d.abandon(ctx, event)
		return
	}
	if !d.awaitTurn(ctx, guard) {
		d.abandon(ctx, event)
	}
}

func (d *sessionDriver) tellAgentLanguage(ctx context.Context) bool {
	announcement, chosen := d.tongue.Announcement()
	return !chosen || d.link.Send(ctx, announcement)
}

func (d *sessionDriver) abandon(ctx context.Context, event contracts.Event) {
	d.recorded.Abandon(ctx)
	if event.T == eventwire.EventInput {
		d.voice.Show(ctx, contracts.Event{T: eventwire.EventAbandoned})
	}
}

func (d *sessionDriver) awaitTurn(ctx context.Context, guard tokenGuard) bool {
	d.metrics.TurnStarted()
	var files outbox.Frame
	defer func() { d.files.Drop(files) }()
	for {
		select {
		case <-ctx.Done():
			d.metrics.TurnAbandoned()
			return false
		case <-d.link.Gone():
			d.metrics.TurnAbandoned()
			return false
		case event, ok := <-d.link.Frames():
			if !ok {
				d.metrics.TurnAbandoned()
				return false
			}
			if event.T == outbox.EventFiles {
				files = d.files.Gather(files, event)
				continue
			}
			if event.T == eventwire.EventReply && event.Done {
				d.completeTurn(ctx, d.settleRecalls(event), files)
				return true
			}
			d.relayTurnEvent(ctx, &guard, event)
		}
	}
}

func (d *sessionDriver) settleRecalls(event contracts.Event) contracts.Event {
	d.recalls.Observe(event)
	event.Injected = memory.WithoutKeys(event.Injected)
	return event
}

func (d *sessionDriver) relayTurnEvent(ctx context.Context, guard *tokenGuard, event contracts.Event) {
	if historywire.IsFrame(event.T) || probewire.IsFrame(event.T) {
		return
	}
	if event.T == eventwire.EventBackendNotice {
		d.voice.NotifyFromAgent(ctx, event)
		return
	}
	d.recorded.Observe(event)
	d.voice.Show(ctx, event)
	d.enforceTokenGuard(ctx, guard, event)
}
