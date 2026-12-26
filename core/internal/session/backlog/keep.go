package backlog

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

// RefuseTurn settles an item whose turn a budget refused: a message a person wrote is kept until the budget allows it,
// anything else is abandoned.
func (b *Backlog) RefuseTurn(ctx context.Context, item Item, reason pause.Reason) {
	text, kept := b.keepRefused(item, reason)
	if item.orchestrated() {
		b.awaited.fail(item.Event.TurnID, ErrRefusedBudget)
	}
	b.showStatus(ctx, text)
	if !kept {
		b.abandon(ctx, item)
	}
}

// Accept lets the turn of an item start. A kept turn that cannot leave the store does not start: it would run again.
func (b *Backlog) Accept(ctx context.Context, item Item) bool {
	if b.forget(item) {
		return true
	}
	b.showStatus(ctx, b.needs.Text(clitext.TurnParkStoreFailed, nil))
	return false
}

func (b *Backlog) showStatus(ctx context.Context, text string) {
	b.needs.Voice.Show(ctx, contracts.Event{T: eventwire.EventStatus, Text: text})
}

func (b *Backlog) keepRefused(item Item, reason pause.Reason) (string, bool) {
	if b.keep(item, reason) {
		return b.keptText(reason), true
	}
	if b.forget(item) {
		return b.needs.Text(clitext.TurnBudgetRefused, b.reasonParams(reason)), false
	}
	return b.needs.Text(clitext.TurnParkStoreFailed, nil), true
}

func (b *Backlog) keptText(reason pause.Reason) string {
	if reason == pause.DayCost {
		return b.needs.Text(clitext.TurnBudgetRefusedParkedDay, nil)
	}
	return b.needs.Text(clitext.TurnBudgetRefusedParked, b.reasonParams(reason))
}

func (b *Backlog) reasonParams(reason pause.Reason) clitext.Params {
	return clitext.Params{clitext.ParamReason: b.needs.Text(reasonLabel(reason), nil)}
}

func (b *Backlog) keep(item Item, reason pause.Reason) bool {
	if item.orchestrated() || !b.kept.Keeps() {
		return false
	}
	kept, err := b.kept.Keep(parkedturns.Turn{
		ID:            item.keptID,
		Event:         item.Event,
		OriginGateway: item.Origin.Gateway,
		OriginID:      item.Origin.ID,
		MessageID:     item.Read.MessageID(),
		Refusal:       reason,
	})
	if err != nil {
		b.log.Error("a refused turn cannot be kept", "err", err)
		return false
	}
	if !kept {
		b.logDropped(item, droppedOverflow)
		return false
	}
	item.Read.Settle()
	b.watchDayCap(reason)
	return true
}

func (b *Backlog) watchDayCap(reason pause.Reason) {
	if reason == pause.DayCost {
		b.needs.DayCap()
	}
}

func (b *Backlog) forget(item Item) bool {
	if err := b.kept.Forget(item.keptID); err != nil {
		b.logStillStored(err)
		b.kept.Hold(item.keptID)
		return false
	}
	return true
}

func (b *Backlog) logStillStored(err error) {
	b.log.Error("a kept turn cannot be removed from the store", "err", err)
}
