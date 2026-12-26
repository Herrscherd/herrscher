package backlog

import (
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

// Resume wakes the backlog so that its kept turns run again if the budget now allows them.
func (b *Backlog) Resume() {
	b.kept.Unhold()
	b.resume()
}

// ResumableAfter reports whether a turn kept for this reason could run again.
func (b *Backlog) ResumableAfter(reason pause.Reason) bool {
	return b.kept.ClaimableAfter(reason)
}

func (b *Backlog) resume() {
	b.retryRemovals()
	if !b.kept.Claimable() {
		return
	}
	if reason := b.needs.Refusal(); reason != 0 {
		b.watchDayCap(reason)
		return
	}
	items := b.claim()
	if err := b.queue.PushFront(items); err != nil {
		for index := range items {
			b.kept.Release(items[index].keptID)
		}
	}
}

func (b *Backlog) claim() []Item {
	turns, round := b.kept.Claim()
	items := make([]Item, 0, len(turns))
	for index := range turns {
		item := keptItem(&turns[index])
		item.resumed = true
		item.interrupts = b.interrupts.Load()
		item.keptRound = round
		items = append(items, item)
	}
	return items
}

func (b *Backlog) retryRemovals() {
	if err := b.kept.RetryHidden(); err != nil {
		b.log.Error("a removed turn is still in the store", "err", err)
	}
}
