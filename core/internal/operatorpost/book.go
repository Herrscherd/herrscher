package operatorpost

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const (
	bookFileMode = 0o600
	bookDirMode  = 0o700
)

type book struct {
	mu     sync.Mutex
	path   string
	aside  string
	write  func(path string, raw []byte, mode os.FileMode) error
	log    *slog.Logger
	warned sync.Once
}

func (b *book) read() ([]Record, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.load()
}

func (b *book) change(edit func([]Record) []Record) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	records, err := b.load()
	if err != nil {
		return err
	}
	return b.save(edit(records))
}

func (b *book) load() ([]Record, error) {
	raw, err := os.ReadFile(b.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []Record
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, b.setAside(err)
	}
	if slices.ContainsFunc(records, func(record Record) bool { return record.Token == "" }) {
		return nil, ErrEntryWithoutToken
	}
	return records, nil
}

func (b *book) setAside(parseErr error) error {
	if err := os.Rename(b.path, b.aside); err != nil {
		return errors.Join(parseErr, err)
	}
	if err := os.Chmod(b.aside, bookFileMode); err != nil {
		return errors.Join(parseErr, err)
	}
	b.warned.Do(func() {
		b.log.Warn("the ledger of the posts for the operator was unreadable: it was set aside and a new one started", "aside", b.aside, "err", parseErr)
	})
	return nil
}

func (b *book) save(records []Record) error {
	if len(records) == 0 {
		if err := os.Remove(b.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(b.path), bookDirMode); err != nil {
		return err
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return err
	}
	return b.write(b.path, raw, bookFileMode)
}
