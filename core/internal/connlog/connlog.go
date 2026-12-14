// Package connlog keeps one append-only JSON Lines journal per connection, rotated once it grows past a megabyte.
package connlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

const (
	dirMode       = 0o700
	fileMode      = 0o600
	maxJournal    = 1 << 20
	journalSuffix = ".jsonl"
)

// ErrEncode reports a record that could not be written as one JSON line.
var ErrEncode = errors.New("connection journal record is not encodable")

// Store is a directory holding one journal per connection.
type Store struct {
	dir string
	mu  sync.Mutex
}

// Open prepares dir as a private journal directory, creating it when missing.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create connection journal directory: %w", err)
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return nil, fmt.Errorf("restrict connection journal directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Append writes record as one JSON line to the journal of connection, rotating that journal first
// when the line would take it past a megabyte.
func (s *Store) Append(connection string, record any) error {
	line, err := json.Marshal(record)
	if err != nil {
		return errors.Join(ErrEncode, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.journal(connection).AppendLine(line); err != nil {
		return fmt.Errorf("write connection journal: %w", err)
	}
	return nil
}

// Read returns the last limit records of connection in the order they were written, across the
// rotated and the current journal. A limit of zero or less returns every record.
func (s *Store) Read(connection string, limit int) ([]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, err := s.journal(connection).Records()
	if err != nil {
		return nil, fmt.Errorf("read connection journal: %w", err)
	}
	records := make([]json.RawMessage, 0, len(lines))
	for _, line := range lines {
		records = append(records, json.RawMessage(line))
	}
	if limit > 0 && len(records) > limit {
		records = slices.Clone(records[len(records)-limit:])
	}
	return records, nil
}

// HasCalls reports whether connection has any journaled record, reading each journal only up to its first non-blank character.
func (s *Store) HasCalls(connection string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.journal(connection).HasRecord()
}

func (s *Store) journal(connection string) jsonl.Journal {
	return jsonl.New(filepath.Join(s.dir, url.QueryEscape(connection)+journalSuffix), fileMode, jsonl.Rotation{Bytes: maxJournal, Generations: 1})
}
