// Package connlog keeps one append-only JSON Lines journal per connection, rotated once it grows past a megabyte.
package connlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const (
	dirMode        = 0o700
	fileMode       = 0o600
	maxJournal     = 1 << 20
	journalSuffix  = ".jsonl"
	rotatedSuffix  = ".1"
	maxJournalLine = 2 * maxJournal
	scanStartSize  = 4 << 10
)

// ErrEncode reports a record that could not be written as one JSON line.
var ErrEncode = errors.New("connection journal record is not encodable")

// ErrRecordTooLarge reports a record whose JSON line, newline included, is longer than Read can scan back.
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

// Append writes record as one JSON line to the journal of connection, rotating that journal first
// when the line would take it past a megabyte, and refuses with ErrRecordTooLarge a line Read could not scan back.
func (s *Store) Append(connection string, record any) error {
	line, err := json.Marshal(record)
	if err != nil {
		return errors.Join(ErrEncode, err)
	}
	line = append(line, '\n')
	if len(line) > maxJournalLine {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrRecordTooLarge, len(line), maxJournalLine)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	size, err := fileSize(path)
	if err != nil {
		return err
	}
	if size > 0 && size+int64(len(line)) > maxJournal {
		if err := os.Rename(path, path+rotatedSuffix); err != nil {
			return fmt.Errorf("rotate connection journal: %w", err)
		}
	}
	return appendLine(path, line)
}

// Read returns the last limit records of connection in the order they were written, across the
// rotated and the current journal. A limit of zero or less returns every record.
func (s *Store) Read(connection string, limit int) ([]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	older, err := readLines(path + rotatedSuffix)
	if err != nil {
		return nil, err
	}
	current, err := readLines(path)
	if err != nil {
		return nil, err
	}
	records := slices.Concat(older, current)
	if limit > 0 && len(records) > limit {
		records = slices.Clone(records[len(records)-limit:])
	}
	return records, nil
}

// HasCalls reports whether connection has a valid record before its first line too long to read, which is an error when reached first.
func (s *Store) HasCalls(connection string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	for _, candidate := range []string{path + rotatedSuffix, path} {
		found, err := hasRecord(candidate)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func hasRecord(path string) (bool, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open connection journal: %w", err)
	}
	found, scanErr := containsRecord(file)
	closeErr := file.Close()
	if err := errors.Join(scanErr, closeErr); err != nil {
		return false, err
	}
	return found, nil
}

func containsRecord(file *os.File) (bool, error) {
	scanner := newJournalScanner(file)
	for scanner.Scan() {
		if isRecord(scanner.Bytes()) {
			return true, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read connection journal: %w", err)
	}
	return false, nil
}

func (s *Store) path(connection string) string {
	return filepath.Join(s.dir, url.QueryEscape(connection)+journalSuffix)
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("inspect connection journal: %w", err)
	}
	return info.Size(), nil
}

func appendLine(path string, line []byte) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return fmt.Errorf("open connection journal: %w", err)
	}
	writeErr := writeTerminatedLine(file, line)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("write connection journal: %w", err)
	}
	return nil
}

func writeTerminatedLine(file *os.File, line []byte) error {
	terminated, err := endsWithNewline(file)
	if err != nil {
		return err
	}
	if !terminated {
		line = append([]byte{'\n'}, line...)
	}
	_, err = file.Write(line)
	return err
}

func endsWithNewline(file *os.File) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("inspect connection journal: %w", err)
	}
	if info.Size() == 0 {
		return true, nil
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, info.Size()-1); err != nil {
		return false, fmt.Errorf("read connection journal tail: %w", err)
	}
	return last[0] == '\n', nil
}

func readLines(path string) ([]json.RawMessage, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open connection journal: %w", err)
	}
	records, scanErr := scanJournal(file)
	closeErr := file.Close()
	return records, errors.Join(scanErr, closeErr)
}

func scanJournal(file *os.File) ([]json.RawMessage, error) {
	var records []json.RawMessage
	scanner := newJournalScanner(file)
	for scanner.Scan() {
		if record, ok := validRecord(scanner.Bytes()); ok {
			records = append(records, record)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read connection journal: %w", err)
	}
	return records, nil
}

func newJournalScanner(file *os.File) *bufio.Scanner {
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, scanStartSize), maxJournalLine)
	return scanner
}

func isRecord(line []byte) bool {
	return json.Valid(bytes.TrimSpace(line))
}

func validRecord(line []byte) (json.RawMessage, bool) {
	if !isRecord(line) {
		return nil, false
	}
	return json.RawMessage(bytes.Clone(bytes.TrimSpace(line))), true
}
