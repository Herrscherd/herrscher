package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/filelock"
)

// Retention is how long a daily ledger file is kept before it is pruned.
const Retention = 120 * day

// ErrLedgerTruncated reports a daily ledger file too large to be read whole, so that the
// totals of its day would be wrong.
var ErrLedgerTruncated = errors.New("usage: a day of the ledger is too large, its totals would be wrong")

// ErrRecordTooLong reports a record whose ledger line would not fit the reader's line bound, so it is refused before any write.
var ErrRecordTooLong = errors.New("usage: a record is too long for one ledger line")

const (
	dayLayout     = time.DateOnly
	fileExt       = ".jsonl"
	lockExt       = ".lock"
	lockDirExt    = ".locks"
	maxLedgerFile = 64 << 20
	maxLedgerLine = 64 << 10
	dirMode       = 0o700
	fileMode      = 0o600
)

// Record is one line of the ledger: what one model spent during one terminal reply.
type Record struct {
	Time        time.Time `json:"time"`
	Session     string    `json:"session"`
	Vendor      string    `json:"vendor"`
	Account     string    `json:"account"`
	Model       string    `json:"model"`
	In          int64     `json:"in"`
	Out         int64     `json:"out"`
	CacheRead   int64     `json:"cacheRead"`
	CacheCreate int64     `json:"cacheCreate"`
	Cost        float64   `json:"cost"`

	CacheCreateHour  int64                      `json:"cacheCreateHour,omitempty"`
	Fast             bool                       `json:"fast,omitempty"`
	LongTier         int64                      `json:"longTier,omitempty"`
	Split            CostSplit                  `json:"split,omitzero"`
	Saved            float64                    `json:"saved,omitempty"`
	Compaction       *Compaction                `json:"compaction,omitempty"`
	InjectedMeasured bool                       `json:"injectedMeasured,omitempty"`
	InjectedTokens   int64                      `json:"injectedTokens,omitempty"`
	ToolOutputs      []contextwindow.ToolOutput `json:"toolOutputs,omitempty"`
	Unpriced         bool                       `json:"-"`
}

// Ledger is the directory of daily JSON lines files, one file per UTC day.
type Ledger struct {
	Dir  string
	Now  func() time.Time
	Days *DayCache
	Log  *slog.Logger
}

func (l Ledger) logger() *slog.Logger {
	if l.Log == nil {
		return slog.Default()
	}
	return l.Log
}

// Append writes the records to the files of their days, then prunes the files
// past the retention.
func (l Ledger) Append(ctx context.Context, records []Record) error {
	if len(records) == 0 {
		return nil
	}
	lines := make(map[string][]byte)
	for index := range records {
		line, err := encodeLine(records[index])
		if err != nil {
			return err
		}
		name := fileName(records[index].Time)
		lines[name] = append(append(lines[name], line...), '\n')
	}
	if err := writeDays(ctx, l.Dir, l.lockDir(), lines); err != nil {
		return err
	}
	return l.Prune()
}

func encodeLine(record Record) ([]byte, error) {
	line, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("usage record: %w", err)
	}
	if len(line) >= maxLedgerLine {
		return nil, fmt.Errorf("usage record: %w", ErrRecordTooLong)
	}
	return line, nil
}

func (l Ledger) lockDir() string {
	return filepath.Clean(l.Dir) + lockDirExt
}

func writeDays(ctx context.Context, dir, lockDir string, lines map[string][]byte) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	if err := os.MkdirAll(lockDir, dirMode); err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(lines)) {
		if err := appendDay(ctx, lockDir, root, name, lines[name]); err != nil {
			return errors.Join(err, root.Close())
		}
	}
	return root.Close()
}

func appendDay(ctx context.Context, lockDir string, root *os.Root, name string, data []byte) error {
	release, err := filelock.Acquire(ctx, filepath.Join(lockDir, name+lockExt))
	if err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	defer release()
	return appendFile(root, name, data)
}

// Prune removes the daily files older than the retention, and the lock files of those days.
func (l Ledger) Prune() error {
	cutoff := truncDay(l.Now().Add(-Retention))
	if err := removeBefore(l.Dir, cutoff, dayOf); err != nil {
		return err
	}
	return removeBefore(l.lockDir(), cutoff, lockDay)
}

func removeBefore(dir string, cutoff time.Time, parse func(string) (time.Time, bool)) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	for _, entry := range entries {
		at, ok := parse(entry.Name())
		if !ok || !at.Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("usage ledger: %w", err)
		}
	}
	return nil
}

func lockDay(name string) (time.Time, bool) {
	base, ok := strings.CutSuffix(name, lockExt)
	if !ok {
		return time.Time{}, false
	}
	return dayOf(base)
}

// Records returns the records of the period, read-only and shared with the cache.
func (l Ledger) Records(rng Range) ([]Record, error) {
	now := l.Now().UTC()
	since := now.Add(-rng.Span())
	root, err := os.OpenRoot(l.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("usage ledger: %w", err)
	}
	if l.Days != nil {
		l.Days.forgetBefore(truncDay(now.Add(-Retention)))
	}
	out, readErr := l.readDays(root, since, now)
	return out, errors.Join(readErr, root.Close())
}

// RecordsSince keeps the records written at since or later.
func RecordsSince(records []Record, since time.Time) []Record {
	return slices.DeleteFunc(slices.Clone(records), func(record Record) bool {
		return record.Time.Before(since)
	})
}

func (l Ledger) readDays(root *os.Root, since, now time.Time) ([]Record, error) {
	var out []Record
	var unreadable error
	for at := truncDay(since); !at.After(now); at = at.AddDate(0, 0, 1) {
		name := fileName(at)
		records, err := l.readDay(root, name, since)
		if err != nil {
			l.logger().Warn("usage ledger: day left out, it could not be read whole", "file", name, "err", err)
			unreadable = errors.Join(unreadable, err)
			continue
		}
		out = append(out, records...)
	}
	return out, unreadable
}

func (l Ledger) readDay(root *os.Root, name string, since time.Time) ([]Record, error) {
	days := l.Days
	if days == nil {
		days = &DayCache{}
	}
	return days.read(root, name, since)
}

func appendFile(root *os.Root, name string, data []byte) error {
	file, err := root.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	payload, err := terminatedPayload(file, data)
	if err != nil {
		return errors.Join(err, file.Close())
	}
	_, writeErr := file.Write(payload)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("usage ledger: %w", err)
	}
	return nil
}

func terminatedPayload(file *os.File, data []byte) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("usage ledger: %w", err)
	}
	if info.Size() == 0 {
		return data, nil
	}
	var last [1]byte
	if _, err := file.ReadAt(last[:], info.Size()-1); err != nil {
		return nil, fmt.Errorf("usage ledger: %w", err)
	}
	if last[0] == '\n' {
		return data, nil
	}
	return append([]byte{'\n'}, data...), nil
}

func fileName(at time.Time) string {
	return at.UTC().Format(dayLayout) + fileExt
}

func dayOf(name string) (time.Time, bool) {
	base, ok := strings.CutSuffix(name, fileExt)
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(dayLayout, base)
	return at, err == nil
}

func truncDay(instant time.Time) time.Time {
	utc := instant.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}
