// Package dayfiles keeps append-only JSON lines logs with one file per UTC day, under a lock per day, pruned past a retention.
package dayfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/internal/boundedlines"
	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

// The names, permissions and bounds of the day files, and how long they are kept.
const (
	Ext        = ".jsonl"
	LockExt    = ".lock"
	LockDirExt = ".locks"
	MaxFile    = 64 << 20
	MaxLine    = 64 << 10
	DirMode    = 0o700
	FileMode   = 0o600
	Day        = 24 * time.Hour
	Retention  = 120 * Day
	layout     = time.DateOnly
)

// ErrTruncated reports a day file too large to be read whole, so that what it holds would be read wrong.
var ErrTruncated = errors.New("dayfiles: a day file is too large to be read whole")

// ErrRecordTooLong reports a record whose line would not fit the reader's line bound, so it is refused before any write.
var ErrRecordTooLong = errors.New("dayfiles: a record is too long for one line")

// FileName is the name of the day file that holds the instant at, in UTC.
func FileName(at time.Time) string {
	return at.UTC().Format(layout) + Ext
}

// DayOf parses the day a file name stands for, and reports false for a name that is not a day file.
func DayOf(name string) (time.Time, bool) {
	base, ok := strings.CutSuffix(name, Ext)
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(layout, base)
	return at, err == nil
}

// TruncDay is the start of the UTC day of instant.
func TruncDay(instant time.Time) time.Time {
	utc := instant.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

// Encode returns the JSON line of value, without its newline, and refuses one that the reader could not hold.
func Encode(value any) ([]byte, error) {
	line, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("dayfiles: %w", err)
	}
	if len(line) >= MaxLine {
		return nil, ErrRecordTooLong
	}
	return line, nil
}

// LockDir is the directory of the lock files of the day files in dir.
func LockDir(dir string) string {
	return filepath.Clean(dir) + LockDirExt
}

// WithDay runs action on the directory dir while holding the lock of the day file name. The action receives the root of dir and must not keep it.
func WithDay(ctx context.Context, dir, name string, action func(root *os.Root) error) error {
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("dayfiles: %w", err)
	}
	if err := os.MkdirAll(LockDir(dir), DirMode); err != nil {
		return fmt.Errorf("dayfiles: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("dayfiles: %w", err)
	}
	lockRoot, err := os.OpenRoot(LockDir(dir))
	if err != nil {
		return errors.Join(fmt.Errorf("dayfiles: %w", err), root.Close())
	}
	release, err := filelock.AcquireIn(ctx, lockRoot, name+LockExt)
	if err != nil {
		return errors.Join(fmt.Errorf("dayfiles: %w", err), lockRoot.Close(), root.Close())
	}
	actionErr := action(root)
	release()
	return errors.Join(actionErr, lockRoot.Close(), root.Close())
}

// Append adds the line data, newline included, to the end of the day file name in dir, under its lock.
func Append(ctx context.Context, dir, name string, data []byte) error {
	return WithDay(ctx, dir, name, func(root *os.Root) error {
		_, err := jsonl.AppendLineIn(root, name, data, FileMode)
		return err
	})
}

// Prune removes the day files of dir older than cutoff, and the lock files of those days.
func Prune(dir string, cutoff time.Time) error {
	if err := removeBefore(dir, cutoff, DayOf); err != nil {
		return err
	}
	return removeBefore(LockDir(dir), cutoff, lockDay)
}

func removeBefore(dir string, cutoff time.Time, parse func(string) (time.Time, bool)) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("dayfiles: %w", err)
	}
	return errors.Join(removeOlderIn(root, cutoff, parse), root.Close())
}

func removeOlderIn(root *os.Root, cutoff time.Time, parse func(string) (time.Time, bool)) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("dayfiles: %w", err)
	}
	for _, entry := range entries {
		at, ok := parse(entry.Name())
		if !ok || !at.Before(cutoff) {
			continue
		}
		if err := root.Remove(entry.Name()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("dayfiles: %w", err)
		}
	}
	return nil
}

func lockDay(name string) (time.Time, bool) {
	base, ok := strings.CutSuffix(name, LockExt)
	if !ok {
		return time.Time{}, false
	}
	return DayOf(base)
}

// Decode reads the lines of one day file and returns the records that decode, with the number of bytes of the complete lines it consumed. A line over MaxLine is skipped, and an unterminated last line is left for the next read.
func Decode[Record any](file io.Reader, name string) ([]Record, int64, error) {
	lines := boundedlines.New(file, MaxLine)
	var out []Record
	var consumed int64
	for {
		line, err := lines.Next()
		if errors.Is(err, io.EOF) {
			return out, consumed, nil
		}
		if err != nil {
			return nil, 0, fmt.Errorf("dayfiles %s: %w", name, err)
		}
		if !line.Terminated {
			return out, consumed, nil
		}
		consumed += line.Size
		if line.TooLong {
			continue
		}
		var value Record
		if json.Unmarshal(line.Data, &value) == nil {
			out = append(out, value)
		}
	}
}
