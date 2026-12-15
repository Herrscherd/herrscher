// Package connlog keeps one append-only JSON Lines journal per connection, rotated once it grows past a megabyte.
package connlog

import (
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

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

const (
	dirMode       = 0o700
	fileMode      = 0o600
	maxJournal    = 1 << 20
	journalSuffix = ".jsonl"
)

func journalRotation() jsonl.Rotation {
	return jsonl.Rotation{Bytes: maxJournal, Generations: 1}
}

// ErrEncode reports a record that could not be written as one JSON line.
var ErrEncode = errors.New("connection journal record is not encodable")

// Store is a directory holding one journal per connection.
type Store struct {
	dir        string
	mu         sync.Mutex
	checkpoint func()
}

// Open prepares dir as a private journal directory, creating it when missing.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create connection journal directory: %w", err)
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return nil, fmt.Errorf("restrict connection journal directory: %w", err)
	}
	return &Store{dir: dir, checkpoint: func() {}}, nil
}

// Append writes record as one JSON line, refusing with jsonl.ErrRecordTooLarge, jsonl.ErrRecordMultiline or jsonl.ErrRecordInvalid a record that would not read back, and refusing with jsonl.ErrRotationBlocked a record that would take the journal past twice its size while it cannot rotate. The result reports a rotation deferred while the record is kept.
func (s *Store) Append(connection string, record any) (jsonl.Appended, error) {
	encoded, err := json.Marshal(record)
	if err != nil {
		return jsonl.Appended{}, errors.Join(ErrEncode, err)
	}
	line, err := jsonl.AsRecord(encoded)
	if err != nil {
		return jsonl.Appended{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return jsonl.Appended{}, fmt.Errorf("open connection journal directory: %w", err)
	}
	appended, err := jsonl.AppendRotatedIn(root, fileName(connection), line, fileMode, journalRotation())
	if err != nil {
		return jsonl.Appended{}, errors.Join(fmt.Errorf("write connection journal: %w", err), root.Close())
	}
	return appended, root.Close()
}

// Read returns the last limit records of connection across its rotated and current journal, all of them when limit is zero or less, with the number of lines too long to read back that it skipped.
func (s *Store) Read(connection string, limit int) ([]json.RawMessage, int, error) {
	var records []json.RawMessage
	skipped := 0
	err := s.visitSnapshot(connection, func(source io.Reader) (bool, error) {
		sectionRecords, sectionSkipped, err := scanJournal(source)
		records = append(records, sectionRecords...)
		skipped += sectionSkipped
		return false, err
	})
	if err != nil {
		return nil, 0, err
	}
	if limit > 0 && len(records) > limit {
		records = slices.Clone(records[len(records)-limit:])
	}
	return records, skipped, nil
}

// HasCalls reports whether connection has a valid record, skipping the lines too long to read back.
func (s *Store) HasCalls(connection string) (bool, error) {
	found := false
	err := s.visitSnapshot(connection, func(source io.Reader) (bool, error) {
		var err error
		found, err = containsRecord(source)
		return found, err
	})
	return found, err
}

// SkippedLines reports how many lines of connection, across its rotated and current journal, are too long to read back.
func (s *Store) SkippedLines(connection string) (int, error) {
	skipped := 0
	err := s.visitSnapshot(connection, func(source io.Reader) (bool, error) {
		sectionSkipped, err := countSkipped(source)
		skipped += sectionSkipped
		return false, err
	})
	if err != nil {
		return 0, err
	}
	return skipped, nil
}

type journalPart struct {
	file   *os.File
	source *io.SectionReader
}

func (s *Store) visitSnapshot(connection string, visitPart func(source io.Reader) (bool, error)) error {
	parts, err := s.snapshot(connection)
	if err != nil {
		return err
	}
	return errors.Join(s.visitParts(parts, visitPart), closeParts(parts))
}

func (s *Store) snapshot(connection string) ([]journalPart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return openParts(s.path(connection))
}

func openParts(path string) ([]journalPart, error) {
	var parts []journalPart
	for _, candidate := range jsonl.New(path, fileMode, journalRotation()).Files() {
		part, found, err := openPart(candidate)
		if err != nil {
			return nil, errors.Join(err, closeParts(parts))
		}
		if found {
			parts = append(parts, part)
		}
	}
	return parts, nil
}

func openPart(path string) (journalPart, bool, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return journalPart{}, false, nil
	}
	if err != nil {
		return journalPart{}, false, fmt.Errorf("open connection journal: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		return journalPart{}, false, errors.Join(fmt.Errorf("inspect connection journal: %w", err), file.Close())
	}
	return journalPart{file: file, source: io.NewSectionReader(file, 0, info.Size())}, true, nil
}

func (s *Store) visitParts(parts []journalPart, visitPart func(source io.Reader) (bool, error)) error {
	for _, part := range parts {
		s.checkpoint()
		stop, err := visitPart(part.source)
		if stop || err != nil {
			return err
		}
	}
	return nil
}

func closeParts(parts []journalPart) error {
	var errs []error
	for _, part := range parts {
		errs = append(errs, part.file.Close())
	}
	return errors.Join(errs...)
}

func containsRecord(source io.Reader) (bool, error) {
	found := false
	err := scanRecords(source, func(record jsonl.Record) bool {
		found = !record.TooLong
		return found
	})
	return found, err
}

func countSkipped(source io.Reader) (int, error) {
	skipped := 0
	err := scanRecords(source, func(record jsonl.Record) bool {
		if record.TooLong {
			skipped++
		}
		return false
	})
	return skipped, err
}

func (s *Store) path(connection string) string {
	return filepath.Join(s.dir, fileName(connection))
}

func fileName(connection string) string {
	return url.QueryEscape(connection) + journalSuffix
}

func scanJournal(source io.Reader) ([]json.RawMessage, int, error) {
	var records []json.RawMessage
	skipped := 0
	err := scanRecords(source, func(record jsonl.Record) bool {
		if record.TooLong {
			skipped++
		} else {
			records = append(records, record.Data)
		}
		return false
	})
	if err != nil {
		return nil, 0, err
	}
	return records, skipped, nil
}

func scanRecords(source io.Reader, visit func(jsonl.Record) bool) error {
	if err := jsonl.ScanRecords(source, visit); err != nil {
		return fmt.Errorf("read connection journal: %w", err)
	}
	return nil
}
