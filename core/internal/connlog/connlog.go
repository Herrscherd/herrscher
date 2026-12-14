// Package connlog keeps one append-only JSON Lines journal per connection, rotated once it grows past a megabyte.
package connlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/boundedlines"
)

const (
	dirMode        = 0o700
	fileMode       = 0o600
	maxJournal     = 1 << 20
	journalSuffix  = ".jsonl"
	rotatedSuffix  = ".1"
	maxJournalLine = 2 * maxJournal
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

// Read returns the last limit records of connection across its rotated and current journal, all of them when limit is zero or less, with the number of lines too long to read back that it skipped.
func (s *Store) Read(connection string, limit int) ([]json.RawMessage, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	older, skippedOlder, err := readLines(path + rotatedSuffix)
	if err != nil {
		return nil, 0, err
	}
	current, skippedCurrent, err := readLines(path)
	if err != nil {
		return nil, 0, err
	}
	records := slices.Concat(older, current)
	if limit > 0 && len(records) > limit {
		records = slices.Clone(records[len(records)-limit:])
	}
	return records, skippedOlder + skippedCurrent, nil
}

// HasCalls reports whether connection has a valid record, skipping the lines too long to read back.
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

// SkippedLines reports how many lines of connection, across its rotated and current journal, are too long to read back.
func (s *Store) SkippedLines(connection string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	older, err := countSkipped(path + rotatedSuffix)
	if err != nil {
		return 0, err
	}
	current, err := countSkipped(path)
	if err != nil {
		return 0, err
	}
	return older + current, nil
}

func hasRecord(path string) (bool, error) {
	found := false
	err := scanFile(path, func(source io.Reader) error {
		var scanErr error
		found, scanErr = containsRecord(source)
		return scanErr
	})
	return found, err
}

func countSkipped(path string) (int, error) {
	skipped := 0
	err := scanFile(path, func(source io.Reader) error {
		return forEachLine(source, func(_ []byte, tooLong bool) bool {
			if tooLong {
				skipped++
			}
			return false
		})
	})
	if err != nil {
		return 0, err
	}
	return skipped, nil
}

func scanFile(path string, scan func(source io.Reader) error) error {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open connection journal: %w", err)
	}
	scanErr := scan(file)
	return errors.Join(scanErr, file.Close())
}

func containsRecord(source io.Reader) (bool, error) {
	found := false
	err := forEachLine(source, func(line []byte, tooLong bool) bool {
		found = !tooLong && isRecord(line)
		return found
	})
	return found, err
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

func readLines(path string) ([]json.RawMessage, int, error) {
	var records []json.RawMessage
	skipped := 0
	err := scanFile(path, func(source io.Reader) error {
		var scanErr error
		records, skipped, scanErr = scanJournal(source)
		return scanErr
	})
	if err != nil {
		return nil, 0, err
	}
	return records, skipped, nil
}

func scanJournal(source io.Reader) ([]json.RawMessage, int, error) {
	var records []json.RawMessage
	skipped := 0
	err := forEachLine(source, func(line []byte, tooLong bool) bool {
		if tooLong {
			skipped++
		} else if record, ok := validRecord(line); ok {
			records = append(records, record)
		}
		return false
	})
	if err != nil {
		return nil, 0, err
	}
	return records, skipped, nil
}

func forEachLine(source io.Reader, visit func(line []byte, tooLong bool) bool) error {
	lines := boundedlines.New(source, maxJournalLine)
	for {
		line, err := lines.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read connection journal: %w", err)
		}
		if visit(line.Data, line.TooLong) {
			return nil
		}
	}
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
