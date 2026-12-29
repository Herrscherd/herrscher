package backlog

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

const testSession = "s1"

var errStoreDown = errors.New("store unavailable")

type memoryStore struct {
	mu         sync.Mutex
	turns      []parkedturns.Turn
	refuseDrop bool
	refuseEdit bool
	added      func()
}

func (s *memoryStore) ParkedTurns(string) []parkedturns.Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.turns)
}

func (s *memoryStore) AddParkedTurn(_ string, turn parkedturns.Turn, limit int) (bool, error) {
	kept := s.add(turn, limit)
	if s.added != nil {
		s.added()
	}
	return kept, nil
}

func (s *memoryStore) add(turn parkedturns.Turn, limit int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index := s.position(turn.ID); index >= 0 {
		s.turns[index].Refusal = turn.Refusal
		return true
	}
	if len(s.turns) >= limit {
		return false
	}
	s.turns = append(s.turns, turn)
	return true
}

func (s *memoryStore) DropParkedTurn(_, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refuseDrop {
		return false, errStoreDown
	}
	index := s.position(id)
	if index < 0 {
		return false, nil
	}
	s.turns = slices.Delete(s.turns, index, index+1)
	return true, nil
}

func (s *memoryStore) EditParkedTurn(_, id string, event contracts.Event) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refuseEdit {
		return false, errStoreDown
	}
	index := s.position(id)
	if index < 0 {
		return false, nil
	}
	s.turns[index].Event = event
	return true, nil
}

func (s *memoryStore) position(id string) int {
	return slices.IndexFunc(s.turns, func(turn parkedturns.Turn) bool { return turn.ID == id })
}

func (s *memoryStore) texts() []string {
	var texts []string
	kept := s.ParkedTurns(testSession)
	for index := range kept {
		texts = append(texts, eventview.Of(kept[index].Event).Text)
	}
	return texts
}

type screen struct {
	mu        sync.Mutex
	shown     []contracts.Event
	published []contracts.Event
}

func (s *screen) Show(_ context.Context, event contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shown = append(s.shown, event)
}

func (s *screen) Publish(event contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.published = append(s.published, event)
}

func (s *screen) texts(kind contracts.EventType) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return textsOf(s.shown, kind)
}

func (s *screen) announced(kind contracts.EventType) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return textsOf(s.published, kind)
}

func textsOf(events []contracts.Event, kind contracts.EventType) []string {
	var texts []string
	for index := range events {
		if eventview.Of(events[index]).Type == kind {
			texts = append(texts, eventview.Of(events[index]).Text)
		}
	}
	return texts
}

type fixture struct {
	*Backlog

	store   *memoryStore
	screen  *screen
	refusal *atomic.Uint32
	dayCaps *atomic.Int32
}

func newFixture() *fixture {
	return fixtureOn(&memoryStore{})
}

func fixtureOn(store *memoryStore) *fixture {
	return configuredFixture(store, func(*Needs) {})
}

func configuredFixture(store *memoryStore, configure func(*Needs)) *fixture {
	fx := &fixture{store: store, screen: &screen{}, refusal: new(atomic.Uint32), dayCaps: new(atomic.Int32)}
	needs := Needs{
		Session:  testSession,
		Capacity: 16,
		Patience: time.Second,
		Store:    store,
		Refusal:  func() pause.Reason { return pause.Reason(fx.refusal.Load()) },
		DayCap:   func() { fx.dayCaps.Add(1) },
		Voice:    fx.screen,
		Announce: fx.screen.Publish,
		Text:     english,
		Now:      time.Now,
		After:    time.After,
		Log:      slog.New(slog.DiscardHandler),
	}
	configure(&needs)
	fx.Backlog = New(needs)
	return fx
}

func english(key clitext.Key, params clitext.Params) string {
	return clitext.NewMessages().For(i18n.English).Text(key, params)
}

func (fx *fixture) refuseFor(reason pause.Reason) {
	fx.refusal.Store(uint32(reason))
}

func (fx *fixture) keepRefusedTurns(t *testing.T, reason pause.Reason, texts ...string) {
	t.Helper()
	before := len(fx.store.ParkedTurns(testSession))
	for _, text := range texts {
		fx.RefuseTurn(t.Context(), input(text), reason)
	}
	if kept := len(fx.store.ParkedTurns(testSession)) - before; kept != len(texts) {
		t.Fatalf("the store kept %d refused turns, want %d", kept, len(texts))
	}
}

func input(text string) Item {
	return Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "leo", Text: text}}}
}

func mustSend(t *testing.T, fx *fixture, items ...Item) {
	t.Helper()
	for index := range items {
		if err := fx.Send(items[index]); err != nil {
			t.Fatalf("%q is refused: %v", eventview.Of(items[index].Event).Text, err)
		}
	}
}

func expectNext(t *testing.T, fx *fixture, texts ...string) []Item {
	t.Helper()
	items := make([]Item, 0, len(texts))
	for _, text := range texts {
		item, ok := fx.Next()
		if !ok || eventview.Of(item.Event).Text != text {
			t.Fatalf("next item is %q (%v), want %q", eventview.Of(item.Event).Text, ok, text)
		}
		items = append(items, item)
	}
	return items
}

func expectNothing(t *testing.T, fx *fixture) {
	t.Helper()
	if item, ok := fx.Next(); ok {
		t.Fatalf("next item is %q, want none", eventview.Of(item.Event).Text)
	}
}

func expectTexts(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s: %q, want %q", what, got, want)
	}
}
