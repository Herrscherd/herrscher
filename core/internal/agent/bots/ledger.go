package bots

import (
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
	At     time.Time `json:"at"`
	Person string    `json:"person"`
}

// Ledger keeps the messages one agent accepted on one gateway, in a file of its own, so that the limits survive a restart.
type Ledger struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
}

// NewLedger returns the ledger stored at path, reading the time from now.
func NewLedger(path string, now func() time.Time) *Ledger {
	return &Ledger{path: path, now: now}
}

// Admit records a message from person when rule lets it through, and returns [contracts.ErrStaySilent] when a limit refuses it, without recording it.
func (l *Ledger) Admit(rule Rule, person string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entries, err := l.load()
	if err != nil {
		return err
	}
	entries = keptSince(entries, now.Add(-ledgerRetention))
	if overLimit(rule, entries, person, now) {
		return contracts.ErrStaySilent
	}
	return l.save(append(entries, Entry{At: now, Person: person}))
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
