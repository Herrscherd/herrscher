// Package parkedturns follows the turns a session keeps aside because a budget cap refused them,
// until they are relaunched or dropped.
package parkedturns

import (
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

// Limit is how many turns one session keeps at most.
const Limit = 8

// Turn is a human turn refused by a budget cap, kept with what is needed to relaunch it as it arrived.
type Turn struct {
	ID            string          `json:"id"`
	Event         contracts.Event `json:"event"`
	OriginGateway string          `json:"originGateway"`
	OriginID      string          `json:"originId"`
	MessageID     string          `json:"messageId,omitempty"`
	Refusal       pause.Reason    `json:"refusal"`
}

// Store keeps the turns of every session across restarts.
type Store interface {
	ParkedTurns(session string) []Turn
	AddParkedTurn(session string, turn Turn, limit int) (bool, error)
	DropParkedTurn(session, turnID string) (bool, error)
	EditParkedTurn(session, turnID string, event contracts.Event) (bool, error)
}

// Book follows the turns kept for one session: those waiting, those claimed for a relaunch, and
// those the store could not forget. It is safe for concurrent use.
type Book struct {
	session string
	store   Store
	round   atomic.Uint64

	mu      sync.Mutex
	claimed map[string]bool
	held    map[string]bool
	gone    map[string]bool
}

// New returns the book of session over store. Without a store the book keeps nothing.
func New(session string, store Store) *Book {
	return &Book{
		session: session,
		store:   store,
		claimed: make(map[string]bool),
		held:    make(map[string]bool),
		gone:    make(map[string]bool),
	}
}

// Keeps reports whether the book has a store to keep turns in.
func (b *Book) Keeps() bool {
	return b.store != nil
}

// Keep stores turn, under a new identifier when it has none, and gives up any claim on it. It
// reports false when the session already keeps Limit turns.
func (b *Book) Keep(turn Turn) (bool, error) {
	if b.store == nil {
		return false, nil
	}
	if turn.ID == "" {
		turn.ID = rand.Text()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	kept, err := b.store.AddParkedTurn(b.session, turn, Limit)
	delete(b.claimed, turn.ID)
	return kept, err
}

// All returns every kept turn in arrival order, claimed or not.
func (b *Book) All() []Turn {
	return b.pick(func(turn *Turn) bool { return !b.gone[turn.ID] })
}

// Waiting returns the kept turns no relaunch has claimed, in arrival order.
func (b *Book) Waiting() []Turn {
	return b.pick(b.waiting)
}

// Claimable reports whether a relaunch would find a turn to claim.
func (b *Book) Claimable() bool {
	return len(b.pick(b.claimable)) > 0
}

// ClaimableAfter reports whether a relaunch would find a turn refused for reason.
func (b *Book) ClaimableAfter(reason pause.Reason) bool {
	return len(b.pick(func(turn *Turn) bool { return turn.Refusal == reason && b.claimable(turn) })) > 0
}

// Claim hands over every claimable turn for a relaunch, with the round the claim belongs to.
func (b *Book) Claim() ([]Turn, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	round := b.round.Load()
	turns := b.pickLocked(b.claimable)
	for index := range turns {
		b.claimed[turns[index].ID] = true
	}
	return turns, round
}

// Interrupt closes the current round: what it claimed must not run any more.
func (b *Book) Interrupt() {
	b.round.Add(1)
}

// Interrupted reports whether the round of a claim has been closed since.
func (b *Book) Interrupted(round uint64) bool {
	return round != b.round.Load()
}

// Release gives a claimed turn back to the waiting ones.
func (b *Book) Release(turnID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.claimed, turnID)
}

// Hold gives a claimed turn back to the waiting ones, but out of reach of a relaunch until Unhold.
func (b *Book) Hold(turnID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.claimed, turnID)
	b.held[turnID] = true
}

// Unhold puts every held turn back within reach of a relaunch.
func (b *Book) Unhold() {
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.held)
}

// Forget removes a turn from the store. An empty identifier names no turn and changes nothing.
func (b *Book) Forget(turnID string) error {
	if turnID == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.forgetLocked(turnID)
}

// Drop removes a waiting turn from the store and returns it. It reports false when no waiting turn
// has this identifier.
func (b *Book) Drop(turnID string) (Turn, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	turns := b.pickLocked(func(turn *Turn) bool { return turn.ID == turnID && b.waiting(turn) })
	if len(turns) == 0 {
		return Turn{}, false, nil
	}
	if err := b.forgetLocked(turnID); err != nil {
		return Turn{}, true, err
	}
	return turns[0], true, nil
}

// Hide takes a turn the store could not forget out of the book. RetryHidden tries the store again.
func (b *Book) Hide(turnID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.claimed, turnID)
	delete(b.held, turnID)
	b.gone[turnID] = true
}

// RetryHidden removes the hidden turns from the store, and returns what it could not remove.
func (b *Book) RetryHidden() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var failures []error
	for turnID := range b.gone {
		if _, err := b.store.DropParkedTurn(b.session, turnID); err != nil {
			failures = append(failures, err)
			continue
		}
		delete(b.gone, turnID)
	}
	return errors.Join(failures...)
}

// Edit replaces the event of a kept turn. It reports false when the store has no such turn.
func (b *Book) Edit(turnID string, event contracts.Event) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.store.EditParkedTurn(b.session, turnID, event)
}

// Messages returns the messages of one conversation that wait in the store as kept turns.
func (b *Book) Messages(gateway, conversation string) []string {
	if b.store == nil {
		return nil
	}
	var messages []string
	turns := b.store.ParkedTurns(b.session)
	for index := range turns {
		turn := &turns[index]
		if turn.MessageID != "" && turn.OriginGateway == gateway && turn.OriginID == conversation {
			messages = append(messages, turn.MessageID)
		}
	}
	return messages
}

func (b *Book) waiting(turn *Turn) bool {
	return !b.claimed[turn.ID] && !b.gone[turn.ID]
}

func (b *Book) claimable(turn *Turn) bool {
	return b.waiting(turn) && !b.held[turn.ID]
}

func (b *Book) pick(wanted func(*Turn) bool) []Turn {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pickLocked(wanted)
}

func (b *Book) pickLocked(wanted func(*Turn) bool) []Turn {
	if b.store == nil {
		return nil
	}
	var picked []Turn
	turns := b.store.ParkedTurns(b.session)
	for index := range turns {
		if wanted(&turns[index]) {
			picked = append(picked, turns[index])
		}
	}
	return picked
}

func (b *Book) forgetLocked(turnID string) error {
	if _, err := b.store.DropParkedTurn(b.session, turnID); err != nil {
		return err
	}
	delete(b.claimed, turnID)
	return nil
}
