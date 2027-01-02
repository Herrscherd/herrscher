package dayfiles

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

// Log is the records of one kind kept in day files under Dir. When gives the instant of a record, and Key the key a record is deduplicated on: a record whose key is already written for its day or the day before is not written again, and a record whose key is not deduplicable is always written.
type Log[Record any, Key comparable] struct {
	Dir  string
	Now  func() time.Time
	When func(Record) time.Time
	Key  func(Record) (Key, bool)
}

// Record appends the records to the day files of their instants, then prunes the day files past the retention.
func (l Log[Record, Key]) Record(ctx context.Context, records []Record) error {
	byDay := make(map[string][]Record)
	for index := range records {
		name := FileName(l.When(records[index]))
		byDay[name] = append(byDay[name], records[index])
	}
	errs := make([]error, 0, len(byDay)+1)
	for _, name := range slices.Sorted(maps.Keys(byDay)) {
		errs = append(errs, l.recordDay(ctx, name, byDay[name]))
	}
	errs = append(errs, Prune(l.Dir, TruncDay(l.now().Add(-Retention))))
	return errors.Join(errs...)
}

func (l Log[Record, Key]) recordDay(ctx context.Context, name string, records []Record) error {
	return WithDay(ctx, l.Dir, name, func(root *os.Root) error {
		written, err := ReadDay[Record](root, name)
		if err != nil {
			return err
		}
		dayBefore, beforeErr := ReadDay[Record](root, FileName(l.When(records[0]).AddDate(0, 0, -1)))
		seen := make(map[Key]bool, len(written)+len(dayBefore))
		for _, record := range slices.Concat(dayBefore, written) {
			key, _ := l.Key(record)
			seen[key] = true
		}
		var data []byte
		for _, record := range records {
			key, deduplicable := l.Key(record)
			if deduplicable && seen[key] {
				continue
			}
			seen[key] = true
			line, encodeErr := Encode(record)
			if encodeErr != nil {
				return fmt.Errorf("dayfiles: %w", encodeErr)
			}
			data = append(append(data, line...), '\n')
		}
		if len(data) == 0 {
			return beforeErr
		}
		_, err = jsonl.AppendLineIn(root, name, data, FileMode)
		return errors.Join(beforeErr, err)
	})
}

// Read returns the records written at since or later, up to now, with the names of the day files that could not be read; those days are left out and the others are still returned.
func (l Log[Record, Key]) Read(since, now time.Time) ([]Record, []string, error) {
	root, err := os.OpenRoot(l.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("dayfiles: %w", err)
	}
	var out []Record
	var unreadable []string
	for at := TruncDay(since); !at.After(now); at = at.AddDate(0, 0, 1) {
		name := FileName(at)
		written, readErr := ReadDay[Record](root, name)
		if readErr != nil {
			unreadable = append(unreadable, name)
			continue
		}
		for _, record := range written {
			if !l.When(record).Before(since) {
				out = append(out, record)
			}
		}
	}
	return out, unreadable, root.Close()
}

func (l Log[Record, Key]) now() time.Time {
	if l.Now == nil {
		return time.Now()
	}
	return l.Now()
}

// ReadDay reads the records of the day file name in root. A file that does not exist holds none.
func ReadDay[Record any](root *os.Root, name string) ([]Record, error) {
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dayfiles %s: %w", name, err)
	}
	defer func() { obs.LogCleanup(file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("dayfiles %s: %w", name, err)
	}
	if info.Size() > MaxFile {
		return nil, ErrTruncated
	}
	written, _, err := Decode[Record](file, name)
	return written, err
}
