package backlog

import (
	"context"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const excerptRunes = 60

type dropCause string

const (
	droppedInterrupted dropCause = "interrupted"
	droppedOverflow    dropCause = "overflow"
)

type dropList struct {
	mu      sync.Mutex
	pending []Item
	wake    chan struct{}
}

func newDropList() *dropList {
	return &dropList{wake: make(chan struct{}, 1)}
}

func (l *dropList) add(item Item) {
	l.mu.Lock()
	l.pending = append(l.pending, item)
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *dropList) take() []Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	taken := l.pending
	l.pending = nil
	return taken
}

// Interrupt drops the kept turns: whoever interrupts the session does not want them to come back.
func (b *Backlog) Interrupt() {
	b.kept.Interrupt()
	waiting := b.kept.Waiting()
	for index := range waiting {
		b.drop(keptItem(&waiting[index]))
	}
	resumed := b.queue.TakeResumed()
	for index := range resumed {
		b.drop(resumed[index])
	}
}

// CancelWaiting marks the messages that wait right now, so that DropInterrupted gives them up.
func (b *Backlog) CancelWaiting() {
	b.interrupts.Add(1)
}

// DropInterrupted gives up an item that an interruption reached before it started, and reports whether it did.
func (b *Backlog) DropInterrupted(ctx context.Context, item Item) bool {
	if item.resumed && b.kept.Interrupted(item.keptRound) {
		b.drop(item)
		return true
	}
	if item.Listed() && !item.orchestrated() && item.interrupts != b.interrupts.Load() {
		b.Abandon(ctx, item)
		return true
	}
	return false
}

// Dropped fires when FlushDropped has something to say.
func (b *Backlog) Dropped() <-chan struct{} {
	return b.drops.wake
}

// FlushDropped tells the author of each dropped turn that it will not run.
func (b *Backlog) FlushDropped(ctx context.Context) {
	dropped := b.drops.take()
	for index := range dropped {
		b.showStatus(ctx, b.needs.Text(clitext.TurnParkInterrupted, clitext.Params{
			clitext.ParamAuthor:  dropped[index].input().Who,
			clitext.ParamExcerpt: excerpt(dropped[index].input().Text),
		}))
		b.abandon(ctx, dropped[index])
	}
}

func (b *Backlog) drop(item Item) {
	b.logDropped(item, droppedInterrupted)
	if !b.forget(item) {
		b.kept.Hide(item.keptID)
	}
	b.drops.add(item)
}

func (b *Backlog) logDropped(item Item, cause dropCause) {
	b.log.Warn("a parked turn will not be relaunched", "reason", string(cause), "author", item.input().Who)
}

func excerpt(text string) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= excerptRunes {
		return string(runes)
	}
	return string(runes[:excerptRunes]) + "..."
}
