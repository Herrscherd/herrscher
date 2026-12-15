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
	dirMode             = 0o700
	fileMode            = 0o600
	maxJournal          = 1 << 20
	journalSuffix       = ".jsonl"
	rotatedSuffix       = ".1"
	maxUnrotatedJournal = 2 * maxJournal
)

// ErrEncode reports a record that could not be written as one JSON line.
var ErrEncode = errors.New("connection journal record is not encodable")

// ErrRotationBlocked reports a journal that stays past twice its size limit because a reader holds it open and it cannot rotate.
var ErrRotationBlocked = errors.New("connection journal rotation is blocked")

// AppendResult reports what Append kept back beyond writing the record: a RotationDeferred error means the record went into the current journal because the rename failed within the bound.
type AppendResult struct {
	RotationDeferred error
}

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

// Append writes record as one JSON line, refusing with jsonl.ErrRecordTooLarge, jsonl.ErrRecordMultiline or jsonl.ErrRecordInvalid a record that would not read back, and reports in the result a rotation deferred while the record is kept.
func (s *Store) Append(connection string, record any) (AppendResult, error) {
	encoded, err := json.Marshal(record)
	if err != nil {
		return AppendResult{}, errors.Join(ErrEncode, err)
	}
	line, err := jsonl.AsRecord(encoded)
	if err != nil {
		return AppendResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.path(connection)
	size, err := fileSize(path)
	if err != nil {
		return AppendResult{}, err
	}
	var result AppendResult
	if grown := size + int64(len(line)); size > 0 && grown > maxJournal {
		result, err = rotate(path, grown)
		if err != nil {
			return AppendResult{}, err
		}
	}
	if _, err := jsonl.New(path, fileMode, jsonl.Rotation{}).AppendLine(line); err != nil {
		return AppendResult{}, fmt.Errorf("write connection journal: %w", err)
	}
	return result, nil
}

func rotate(path string, grownSize int64) (AppendResult, error) {
	renameErr := os.Rename(path, path+rotatedSuffix)
	if renameErr == nil {
		return AppendResult{}, nil
	}
	if grownSize > maxUnrotatedJournal {
		return AppendResult{}, fmt.Errorf("%w: %w", ErrRotationBlocked, renameErr)
	}
	return AppendResult{RotationDeferred: fmt.Errorf("rotate connection journal: %w", renameErr)}, nil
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
	for _, candidate := range []string{path + rotatedSuffix, path} {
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
