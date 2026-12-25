package backlog

import (
	"context"
	"sync"
)

type ask struct {
	turnID  string
	reply   chan string
	failure chan error
}

type awaitedReply struct {
	mu      sync.Mutex
	pending *ask
}

func (a *awaitedReply) expect(turnID string) *ask {
	expected := &ask{turnID: turnID, reply: make(chan string, 1), failure: make(chan error, 1)}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending = expected
	return expected
}

func (a *awaitedReply) settle(turnID string, tell func(*ask)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil || a.pending.turnID != turnID {
		return
	}
	tell(a.pending)
	a.pending = nil
}

func (a *awaitedReply) forget(expected *ask) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == expected {
		a.pending = nil
	}
}

func (a *awaitedReply) fail(turnID string, err error) {
	a.settle(turnID, func(expected *ask) { expected.failure <- err })
}

func (a *awaitedReply) answer(turnID, text string) {
	a.settle(turnID, func(expected *ask) { expected.reply <- text })
}

// Ask adds a task and waits for the reply of its turn.
func (b *Backlog) Ask(ctx context.Context, task, turnID string) (string, error) {
	expected := b.awaited.expect(turnID)
	item := seed(task, turnID)
	item.interrupts = b.interrupts.Load()
	if err := b.queue.Push(ctx.Done(), item, nil); err != nil {
		b.abandon(ctx, item)
		b.awaited.forget(expected)
		return "", err
	}
	select {
	case reply := <-expected.reply:
		return reply, nil
	case err := <-expected.failure:
		return "", err
	case <-ctx.Done():
		b.awaited.forget(expected)
		return expected.lastWord()
	}
}

func (a *ask) lastWord() (string, error) {
	select {
	case reply := <-a.reply:
		return reply, nil
	case err := <-a.failure:
		return "", err
	default:
		return "", ErrTimeout
	}
}

// Answer gives the reply of a turn to whoever asked for it.
func (b *Backlog) Answer(turnID, text string) {
	b.awaited.answer(turnID, text)
}
