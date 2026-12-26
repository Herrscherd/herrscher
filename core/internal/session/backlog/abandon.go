package backlog

import (
	"context"
)

// Unstarted settles an item the session took and could not start before it stopped.
func (b *Backlog) Unstarted(ctx context.Context, item Item) {
	if item.Read != nil && !b.closing.Load() {
		return
	}
	b.Abandon(ctx, item)
}

// Abandon gives up an item that did not start. A kept turn stays kept when the session is stopping.
func (b *Backlog) Abandon(ctx context.Context, item Item) {
	if item.kept() && ctx.Err() != nil {
		b.kept.Release(item.keptID)
		return
	}
	if b.forget(item) {
		b.abandon(ctx, item)
	}
}

// AbandonKept is what gives up the turns kept right now, once the session is closed.
func (b *Backlog) AbandonKept() func(context.Context) {
	kept := b.kept.All()
	return func(ctx context.Context) {
		for index := range kept {
			b.abandon(ctx, keptItem(&kept[index]))
		}
	}
}

func (b *Backlog) retire(ctx context.Context, item Item) {
	if item.Read == nil || b.closing.Load() {
		b.abandon(ctx, item)
	}
}

func (b *Backlog) abandon(ctx context.Context, item Item) {
	defer item.Read.Settle()
	if !item.Listed() {
		return
	}
	b.awaited.fail(item.Event.TurnID, ErrAbandoned)
	if item.Exchange.FromSession() {
		b.needs.Voice.Publish(item.abandoned())
		return
	}
	b.needs.Voice.Show(context.WithoutCancel(ctx), item.abandoned())
}
