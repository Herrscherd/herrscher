// Package backlog holds what a session still has to do: the messages that wait for their turn and the turns a budget
// refused, kept until they can run. It says what becomes of each of them: run, kept, dropped, edited or abandoned.
package backlog

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

const keySession = "session"

// Voice shows what the backlog has to say. Show reaches everyone who follows the session, Publish only its screens.
type Voice interface {
	Publish(event contracts.Event)
	Show(ctx context.Context, event contracts.Event)
}

// Needs is what a backlog works with.
type Needs struct {
	Session  string
	Capacity int
	Patience time.Duration
	Store    parkedturns.Store
	Refusal  func() pause.Reason
	DayCap   func()
	Voice    Voice
	Announce func(contracts.Event)
	Text     func(key clitext.Key, params clitext.Params) string
	Now      func() time.Time
	After    func(time.Duration) <-chan time.Time
	Log      *slog.Logger
}

// Backlog is the work one session has waiting.
type Backlog struct {
	needs      Needs
	log        *slog.Logger
	queue      *turnqueue.Queue[Item]
	kept       *parkedturns.Book
	drops      *dropList
	awaited    awaitedReply
	interrupts atomic.Uint64
	closing    atomic.Bool
}

// New is the backlog of a session, with the turns its store kept.
func New(needs Needs) *Backlog {
	backlog := &Backlog{
		needs: needs,
		log:   needs.Log.With(keySession, needs.Session),
		kept:  parkedturns.New(needs.Session, needs.Store),
		drops: newDropList(),
	}
	backlog.queue = turnqueue.New[Item](needs.Capacity, needs.Now, backlog.announceChange)
	return backlog
}

func (b *Backlog) announceChange(change contracts.QueueOp, messageID string) {
	b.needs.Announce(contracts.Event{T: eventwire.EventQueue, Value: messageID, Queue: &contracts.QueueChange{Op: change}})
}

// Send adds an item, and announces a message it could not take in time.
func (b *Backlog) Send(item Item) error {
	err := b.Offer(item)
	if err != nil {
		b.Refuse(item)
	}
	return err
}

// Offer adds an item, and only returns the refusal of one it could not take in time.
func (b *Backlog) Offer(item Item) error {
	item.interrupts = b.interrupts.Load()
	return b.queue.Push(nil, item, b.needs.After(b.needs.Patience))
}

// Refuse announces that a message will not run.
func (b *Backlog) Refuse(item Item) {
	if item.Listed() {
		b.needs.Announce(item.abandoned())
	}
}

// Submit adds a message and waits for a place as long as the context allows.
func (b *Backlog) Submit(ctx context.Context, item Item) error {
	item.interrupts = b.interrupts.Load()
	err := b.queue.Push(ctx.Done(), item, nil)
	if err != nil {
		b.retire(ctx, item)
	}
	return err
}

// Wakeup fires when an item may be ready for Next.
func (b *Backlog) Wakeup() <-chan struct{} {
	return b.queue.Wakeup()
}

// Next takes the item to run now. The kept turns that may run again come first.
func (b *Backlog) Next() (Item, bool) {
	b.resume()
	return b.queue.Take()
}

// Len is the number of items in the queue.
func (b *Backlog) Len() int {
	return b.queue.Len()
}

// CloseForGood says that the session will not come back, so what still waits is lost. The function it returns takes
// that back.
func (b *Backlog) CloseForGood() func() {
	b.closing.Store(true)
	return func() { b.closing.Store(false) }
}

// Close refuses any new item and settles the ones that wait: a kept turn stays kept, a message read in a salon will be
// read again, the others are abandoned.
func (b *Backlog) Close(ctx context.Context) {
	b.retryRemovals()
	waiting := b.queue.Close()
	for index := range waiting {
		if waiting[index].kept() {
			b.kept.Release(waiting[index].keptID)
			continue
		}
		b.retire(ctx, waiting[index])
	}
}
