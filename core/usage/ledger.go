package usage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
)

// Retention is how long a daily ledger file is kept before it is pruned.
const Retention = dayfiles.Retention

// ErrLedgerTruncated reports a daily ledger file too large to be read whole, so that the
// totals of its day would be wrong.
var ErrLedgerTruncated = errors.New("usage: a day of the ledger is too large, its totals would be wrong")

// ErrRecordTooLong reports a record whose ledger line would not fit the reader's line bound, so it is refused before any write.
var ErrRecordTooLong = dayfiles.ErrRecordTooLong

const (
	fileExt       = dayfiles.Ext
	lockExt       = dayfiles.LockExt
	maxLedgerFile = dayfiles.MaxFile
	maxLedgerLine = dayfiles.MaxLine
	dirMode       = dayfiles.DirMode
	fileMode      = dayfiles.FileMode
)

// Record is one line of the ledger: what one model spent during one terminal reply.
type Record struct {
	Time        time.Time `json:"time"`
	Session     string    `json:"session"`
	Vendor      string    `json:"vendor"`
	Account     string    `json:"account"`
	Person      string    `json:"person,omitempty"`
	Connection  string    `json:"connection,omitempty"`
	Project     string    `json:"project,omitempty"`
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
	Subscription     bool                       `json:"subscription,omitempty"`
}

// Ledger is the directory of daily JSON lines files, one file per UTC day.
type Ledger struct {
	Dir      string
	Now      func() time.Time
	Location *time.Location
	Days     *DayCache
	Log      *slog.Logger
}

// LocalNow is the current instant in the location the monthly periods are counted in, the host's local zone unless Location is set.
func (l Ledger) LocalNow() time.Time {
	location := l.Location
	if location == nil {
		location = time.Local
	}
	return l.Now().In(location)
}

// Append writes the records to the files of their days, then prunes the files
// past the retention.
func (l Ledger) Append(ctx context.Context, records []Record) error {
	if len(records) == 0 {
		return nil
	}
	lines := make(map[string][]byte)
	for index := range records {
		line, err := dayfiles.Encode(records[index])
		if err != nil {
			return fmt.Errorf("usage record: %w", err)
		}
		name := fileName(records[index].Time)
		lines[name] = append(append(lines[name], line...), '\n')
	}
	for _, name := range slices.Sorted(maps.Keys(lines)) {
		if err := dayfiles.Append(ctx, l.Dir, name, lines[name]); err != nil {
			return fmt.Errorf("usage ledger: %w", err)
		}
	}
	return l.Prune()
}

func (l Ledger) lockDir() string {
	return dayfiles.LockDir(l.Dir)
}

// Prune removes the daily files older than the retention, and the lock files of those days.
func (l Ledger) Prune() error {
	return dayfiles.Prune(l.Dir, truncDay(l.Now().Add(-Retention)))
}

// Records returns the records of the period, read-only and shared with the cache.
func (l Ledger) Records(rng Range) ([]Record, error) {
	now := l.LocalNow()
	return l.recordsBetween(rng.Since(now), now)
}

// RecordsFrom returns the records written at since or later, up to now, read-only and shared with the cache.
func (l Ledger) RecordsFrom(since time.Time) ([]Record, error) {
	return l.recordsBetween(since, l.LocalNow())
}

func (l Ledger) recordsBetween(since, now time.Time) ([]Record, error) {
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
			l.Log.Warn("usage ledger: day left out, it could not be read whole", "file", name, "err", err)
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

func fileName(at time.Time) string {
	return dayfiles.FileName(at)
}

func dayOf(name string) (time.Time, bool) {
	return dayfiles.DayOf(name)
}

func truncDay(instant time.Time) time.Time {
	return dayfiles.TruncDay(instant)
}
