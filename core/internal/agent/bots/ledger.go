package bots

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	ledgerFileMode  = 0o600
	ledgerRetention = 7 * 24 * time.Hour
	perMinuteWindow = time.Minute
	perHourWindow   = time.Hour
)

// Entry is one message an agent accepted from a person, kept for the limits and the count of the last seven days.
type Entry struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Person string    `json:"person"`
}

// Ledger keeps the messages one agent accepted on one gateway, in a file of its own, so that the limits survive a restart.
type Ledger struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
}

// Reservation is a message the ledger counted before it was sent. Release gives the count back when the send fails.
type Reservation struct {
	ledger *Ledger
	id     string
}

// NewLedger returns the ledger stored at path, reading the time from now.
func NewLedger(path string, now func() time.Time) *Ledger {
	return &Ledger{path: path, now: now}
}

// Reserve counts a message from person when rule lets it through, and returns [contracts.ErrStaySilent] when a limit refuses it, without counting it.
func (l *Ledger) Reserve(rule Rule, person string) (Reservation, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entries, err := l.load()
	if err != nil {
		return Reservation{}, err
	}
	entries = keptSince(entries, now.Add(-ledgerRetention))
	if overLimit(rule, entries, person, now) {
		return Reservation{}, contracts.ErrStaySilent
	}
	entry := Entry{ID: rand.Text(), At: now, Person: person}
	if err := l.save(append(entries, entry)); err != nil {
		return Reservation{}, err
	}
	return Reservation{ledger: l, id: entry.ID}, nil
}

// Release gives back the message a reservation counted, because it was not sent. The zero reservation releases nothing.
func (r Reservation) Release() error {
	if r.ledger == nil {
		return nil
	}
	return r.ledger.drop(r.id)
}

// Count returns how many messages the ledger kept in the last seven days.
func (l *Ledger) Count() (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entries, err := l.load()
	if err != nil {
		return 0, err
	}
	return len(keptSince(entries, l.now().Add(-ledgerRetention))), nil
}

func (l *Ledger) drop(entryID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	entries, err := l.load()
	if err != nil {
		return err
	}
	return l.save(slices.DeleteFunc(entries, func(entry Entry) bool { return entry.ID == entryID }))
}

func overLimit(rule Rule, entries []Entry, person string, now time.Time) bool {
	if rule.PerMinute > 0 && countSince(entries, "", now.Add(-perMinuteWindow)) >= rule.PerMinute {
		return true
	}
	return rule.Hourly > 0 && countSince(entries, person, now.Add(-perHourWindow)) >= rule.Hourly
}

func countSince(entries []Entry, person string, since time.Time) int {
	count := 0
	for _, entry := range entries {
		if entry.At.After(since) && (person == "" || entry.Person == person) {
			count++
		}
	}
	return count
}

func keptSince(entries []Entry, since time.Time) []Entry {
	return slices.DeleteFunc(entries, func(entry Entry) bool { return !entry.At.After(since) })
}

func (l *Ledger) load() ([]Entry, error) {
	raw, err := os.ReadFile(filepath.Clean(l.path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read bot ledger: %w", err)
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("bot ledger: %w", err)
	}
	return entries, nil
}

func (l *Ledger) save(entries []Entry) error {
	raw, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("encode bot ledger: %w", err)
	}
	return atomicfile.Write(l.path, raw, ledgerFileMode)
}
