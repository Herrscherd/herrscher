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

// ErrRecordTooLarge reports a record whose JSON line, newline included, is longer than Read keeps, so Read would skip it.
var ErrRecordTooLarge = errors.New("connection journal record is too large to read back")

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

// Append writes record as one JSON line, refusing with ErrRecordTooLarge a line Read would skip.
func (s *Store) Append(connection string, record any) error {
	line, err := json.Marshal(record)
	if err != nil {
		return errors.Join(ErrEncode, err)
	}
	line = append(line, '\n')
	if len(line) > jsonl.MaxRecordLine {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrRecordTooLarge, len(line), jsonl.MaxRecordLine)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.journal(connection).AppendLine(line); err != nil {
		return fmt.Errorf("write connection journal: %w", err)
	}
	return nil
}

// Read returns the last limit records of connection across its rotated and current journal, all of them when limit is zero or less, with the number of lines too long to read back that it skipped.
func (s *Store) Read(connection string, limit int) ([]json.RawMessage, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, skipped, err := s.journal(connection).Records()
	if err != nil {
		return nil, 0, fmt.Errorf("read connection journal: %w", err)
	}
	records := make([]json.RawMessage, 0, len(lines))
	for _, line := range lines {
		records = append(records, json.RawMessage(line))
	}
	if limit > 0 && len(records) > limit {
		records = slices.Clone(records[len(records)-limit:])
	}
	return records, skipped, nil
}

// HasCalls reports whether connection has a valid record, skipping the lines too long to read back.
func (s *Store) HasCalls(connection string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.journal(connection).HasRecord()
}

// SkippedLines reports how many lines of connection, across its rotated and current journal, are too long to read back.
func (s *Store) SkippedLines(connection string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, skipped, err := s.journal(connection).Records()
	if err != nil {
		return 0, fmt.Errorf("read connection journal: %w", err)
	}
	return skipped, nil
}

func (s *Store) journal(connection string) jsonl.Journal {
	return jsonl.New(filepath.Join(s.dir, url.QueryEscape(connection)+journalSuffix), fileMode, jsonl.Rotation{Bytes: maxJournal, Generations: 1})
}
