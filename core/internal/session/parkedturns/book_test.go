package parkedturns_test

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

var errStore = errors.New("the store is read-only")

type memoryStore struct {
	turns    []parkedturns.Turn
	dropping error
}

func (m *memoryStore) ParkedTurns(string) []parkedturns.Turn {
	return slices.Clone(m.turns)
}

func (m *memoryStore) AddParkedTurn(_ string, turn parkedturns.Turn, limit int) (bool, error) {
	if len(m.turns) >= limit {
		return false, nil
	}
	m.turns = append(m.turns, turn)
	return true, nil
}

func (m *memoryStore) DropParkedTurn(_, id string) (bool, error) {
	if m.dropping != nil {
		return false, m.dropping
	}
	before := len(m.turns)
	m.turns = slices.DeleteFunc(m.turns, func(turn parkedturns.Turn) bool { return turn.ID == id })
	return len(m.turns) < before, nil
}

func (m *memoryStore) EditParkedTurn(_, id string, event contracts.Event) (bool, error) {
	for index := range m.turns {
		if m.turns[index].ID == id {
			m.turns[index].Event = event
			return true, nil
		}
	}
	return false, nil
}

func bookOf(ids ...string) (*parkedturns.Book, *memoryStore) {
	store := &memoryStore{}
	for _, id := range ids {
		store.turns = append(store.turns, parkedturns.Turn{ID: id, Refusal: pause.Cost})
	}
	return parkedturns.New("api", store), store
}

func idsOf(turns []parkedturns.Turn) []string {
	ids := make([]string, 0, len(turns))
	for index := range turns {
		ids = append(ids, turns[index].ID)
	}
	return ids
}

func wantIDs(t *testing.T, what string, turns []parkedturns.Turn, want ...string) {
	t.Helper()
	if got := idsOf(turns); !slices.Equal(got, want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}

func TestATurnIsKeptUnderAnIdentifierOfItsOwn(t *testing.T) {
	book, store := bookOf()
	for range parkedturns.Limit {
		if kept, err := book.Keep(parkedturns.Turn{}); err != nil || !kept {
			t.Fatalf("keep = %v, %v", kept, err)
		}
	}
	if kept, err := book.Keep(parkedturns.Turn{}); err != nil || kept {
		t.Fatalf("keep over the limit = %v, %v, want a refusal", kept, err)
	}
	ids := idsOf(store.turns)
	slices.Sort(ids)
	if len(slices.Compact(ids)) != parkedturns.Limit || ids[0] == "" {
		t.Fatalf("identifiers = %v, want one for each turn", ids)
	}
}

func TestAClaimedTurnIsOfferedOnlyOnceUntilReleased(t *testing.T) {
	book, _ := bookOf("a", "b")
	claimed, _ := book.Claim()
	wantIDs(t, "claimed", claimed, "a", "b")
	if book.Claimable() {
		t.Fatal("a claimed turn is still offered")
	}
	wantIDs(t, "waiting", book.Waiting())
	wantIDs(t, "kept", book.All(), "a", "b")

	book.Release("b")
	claimed, _ = book.Claim()
	wantIDs(t, "claimed after the release", claimed, "b")
}

func TestAnInterruptEndsTheClaimsMadeBefore(t *testing.T) {
	book, _ := bookOf("a")
	_, before := book.Claim()
	if book.Interrupted(before) {
		t.Fatal("a claim is interrupted with no interrupt")
	}
	book.Interrupt()
	if !book.Interrupted(before) {
		t.Fatal("a claim survives an interrupt")
	}
	book.Release("a")
	if _, after := book.Claim(); book.Interrupted(after) {
		t.Fatal("a claim made after the interrupt is interrupted")
	}
}

func TestAHeldTurnWaitsOutOfReachOfARelaunch(t *testing.T) {
	book, _ := bookOf("a")
	book.Claim()
	book.Hold("a")
	if book.Claimable() || book.ClaimableAfter(pause.Cost) {
		t.Fatal("a held turn is offered to a relaunch")
	}
	wantIDs(t, "waiting", book.Waiting(), "a")
	book.Unhold()
	if !book.ClaimableAfter(pause.Cost) || book.ClaimableAfter(pause.DayCost) {
		t.Fatal("the turn is not offered again for its own refusal only")
	}
}

func TestAWaitingTurnIsDroppedOnce(t *testing.T) {
	book, store := bookOf("a", "b")
	turn, found, err := book.Drop("a")
	if err != nil || !found || turn.ID != "a" {
		t.Fatalf("drop = %q, %v, %v", turn.ID, found, err)
	}
	if _, found, err = book.Drop("a"); err != nil || found {
		t.Fatalf("second drop = %v, %v, want no turn", found, err)
	}
	book.Claim()
	if _, found, err = book.Drop("b"); err != nil || found {
		t.Fatalf("drop of a claimed turn = %v, %v, want no turn", found, err)
	}
	wantIDs(t, "stored", store.turns, "b")
}

func TestADropTheStoreRefusesLeavesTheTurnWaiting(t *testing.T) {
	book, store := bookOf("a")
	store.dropping = errStore
	if _, _, err := book.Drop("a"); !errors.Is(err, errStore) {
		t.Fatalf("drop = %v, want the store's refusal", err)
	}
	wantIDs(t, "waiting", book.Waiting(), "a")
}

func TestAHiddenTurnIsRemovedOnceTheStoreAccepts(t *testing.T) {
	book, store := bookOf("a")
	store.dropping = errStore
	book.Hide("a")
	wantIDs(t, "kept", book.All())
	if err := book.RetryHidden(); !errors.Is(err, errStore) {
		t.Fatalf("retry = %v, want the store's refusal", err)
	}
	store.dropping = nil
	if err := book.RetryHidden(); err != nil {
		t.Fatalf("retry = %v", err)
	}
	wantIDs(t, "stored", store.turns)
}

func TestMessagesAreThoseOfTheConversation(t *testing.T) {
	book, store := bookOf()
	store.turns = []parkedturns.Turn{
		{ID: "a", OriginGateway: "banyan", OriginID: "S1", MessageID: "1"},
		{ID: "b", OriginGateway: "banyan", OriginID: "S2", MessageID: "2"},
		{ID: "c", OriginGateway: "other", OriginID: "S1", MessageID: "3"},
		{ID: "d", OriginGateway: "banyan", OriginID: "S1"},
	}
	if got := book.Messages("banyan", "S1"); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("messages = %v, want the one of that conversation", got)
	}
}

func TestABookWithoutStoreKeepsNothing(t *testing.T) {
	book := parkedturns.New("api", nil)
	if kept, err := book.Keep(parkedturns.Turn{}); err != nil || kept || book.Keeps() {
		t.Fatalf("keep = %v, %v, want nothing kept", kept, err)
	}
	if book.Claimable() || book.Messages("banyan", "S1") != nil {
		t.Fatal("a book without a store offers turns")
	}
	if err := errors.Join(book.Forget(""), book.RetryHidden()); err != nil {
		t.Fatalf("nothing to forget, got %v", err)
	}
}
