package bridgecall

import (
	"context"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type bridge struct {
	*Calls

	link    *bridgelink.Link
	to      chan contracts.Event
	from    chan contracts.Event
	givenUp int
}

func newBridge(t *testing.T) *bridge {
	t.Helper()
	b := &bridge{to: make(chan contracts.Event), from: make(chan contracts.Event)}
	b.link = bridgelink.New(b.to, b.from)
	if err := b.link.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.Calls = New(Needs{Link: b.link, GiveUp: func() { b.givenUp++ }})
	return b
}

func (b *bridge) sendTurnFrames(count int) {
	for index := range count {
		b.from <- contracts.Event{Body: contracts.ChunkEvent{Text: strconv.Itoa(index)}}
	}
}

func (b *bridge) requireTurnFrames(t *testing.T, count int) {
	t.Helper()
	for want := range count {
		if frame := <-b.link.Frames(); eventview.Of(frame).Text != strconv.Itoa(want) {
			t.Fatalf("turn frame %d = %+v: frames reordered or lost", want, frame)
		}
	}
}

type answer[T any] struct {
	value T
	err   error
}

func ask[T any](call func() (T, error)) <-chan answer[T] {
	answered := make(chan answer[T], 1)
	go func() {
		value, err := call()
		answered <- answer[T]{value: value, err: err}
	}()
	return answered
}

func (b *bridge) askSizes(ctx context.Context) <-chan answer[[]contracts.InjectedPart] {
	return ask(func() ([]contracts.InjectedPart, error) { return b.Sizes(ctx) })
}

func (b *bridge) startRead(ctx context.Context) <-chan answer[contracts.History] {
	return ask(func() (contracts.History, error) { return b.ReadHistory(ctx) })
}

func (b *bridge) askCompaction(ctx context.Context, onEvent func(backend.Event)) <-chan answer[backend.CompactResult] {
	return ask(func() (backend.CompactResult, error) {
		return b.Compact(ctx, backend.CompactRequest{Trigger: contracts.TriggerManual}, onEvent)
	})
}
