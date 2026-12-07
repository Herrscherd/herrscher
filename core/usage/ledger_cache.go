package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
	"time"
)

// DayCache keeps the decoded records of the daily ledger files, so a day is decoded
// once and only the lines appended since are read afterwards. A file that shrank or
// changed in place is decoded again from the start. Safe for concurrent use.
type DayCache struct {
	mu   sync.Mutex
	days map[string]*cachedDay
}

type cachedDay struct {
	offset  int64
	modTime time.Time
	records []Record
}

func (c *DayCache) read(root *os.Root, name string, since time.Time) ([]Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	file, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		delete(c.days, name)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("usage ledger: %w", err)
	}
	day, readErr := c.refresh(file, name)
	if err := errors.Join(readErr, file.Close()); err != nil {
		delete(c.days, name)
		return nil, err
	}
	return recordsFrom(day.records, since), nil
}

func (c *DayCache) refresh(file *os.File, name string) (*cachedDay, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("usage ledger %s: %w", name, err)
	}
	if info.Size() > maxLedgerFile {
		return nil, ErrLedgerTruncated
	}
	day := c.days[name]
	if day == nil || info.Size() < day.offset || (info.Size() == day.offset && !info.ModTime().Equal(day.modTime)) {
		day = &cachedDay{}
	}
	if info.Size() > day.offset {
		if _, err := file.Seek(day.offset, io.SeekStart); err != nil {
			return nil, fmt.Errorf("usage ledger %s: %w", name, err)
		}
		records, consumed, err := decodeLines(file, name)
		if err != nil {
			return nil, err
		}
		day = &cachedDay{offset: day.offset + consumed, records: append(day.records[:len(day.records):len(day.records)], records...)}
	}
	day.modTime = info.ModTime()
	if c.days == nil {
		c.days = make(map[string]*cachedDay)
	}
	c.days[name] = day
	return day, nil
}

func (c *DayCache) forgetBefore(cutoff time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for name := range c.days {
		if at, ok := dayOf(name); ok && at.Before(cutoff) {
			delete(c.days, name)
		}
	}
}

func decodeLines(file io.Reader, name string) ([]Record, int64, error) {
	reader := bufio.NewReaderSize(file, maxLedgerLine)
	var out []Record
	var consumed int64
	for {
		line, err := reader.ReadSlice('\n')
		switch {
		case errors.Is(err, io.EOF):
			return out, consumed, nil
		case errors.Is(err, bufio.ErrBufferFull):
			return nil, 0, fmt.Errorf("usage ledger %s: %w", name, bufio.ErrTooLong)
		case err != nil:
			return nil, 0, fmt.Errorf("usage ledger %s: %w", name, err)
		}
		consumed += int64(len(line))
		var record Record
		if json.Unmarshal(bytes.TrimSuffix(line, []byte{'\n'}), &record) == nil {
			out = append(out, record)
		}
	}
}

func recordsFrom(records []Record, since time.Time) []Record {
	for index := range records {
		if records[index].Time.Before(since) {
			return RecordsSince(records, since)
		}
	}
	return records[:len(records):len(records)]
}
