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

// DayCache keeps the records of each daily ledger file and decodes only what is appended to it.
type DayCache struct {
	mu   sync.Mutex
	days map[string]*cachedDay
}

type cachedDay struct {
	mu      sync.Mutex
	offset  int64
	modTime time.Time
	records []Record
}

func (c *DayCache) read(root *os.Root, name string, since time.Time) ([]Record, error) {
	day := c.day(name)
	day.mu.Lock()
	defer day.mu.Unlock()
	file, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		c.forget(name)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("usage ledger: %w", err)
	}
	readErr := day.refresh(file, name)
	if err := errors.Join(readErr, file.Close()); err != nil {
		c.forget(name)
		return nil, err
	}
	return recordsFrom(day.records, since), nil
}

func (c *DayCache) day(name string) *cachedDay {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.days == nil {
		c.days = make(map[string]*cachedDay)
	}
	day, ok := c.days[name]
	if !ok {
		day = &cachedDay{}
		c.days[name] = day
	}
	return day
}

func (c *DayCache) forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.days, name)
}

func (d *cachedDay) refresh(file *os.File, name string) error {
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("usage ledger %s: %w", name, err)
	}
	if info.Size() > maxLedgerFile {
		return ErrLedgerTruncated
	}
	if info.Size() < d.offset || (info.Size() == d.offset && !info.ModTime().Equal(d.modTime)) {
		d.offset, d.records = 0, nil
	}
	if info.Size() > d.offset {
		if _, err := file.Seek(d.offset, io.SeekStart); err != nil {
			return fmt.Errorf("usage ledger %s: %w", name, err)
		}
		records, consumed, err := decodeLines(file, name)
		if err != nil {
			return err
		}
		d.records = append(d.records[:len(d.records):len(d.records)], records...)
		d.offset += consumed
	}
	d.modTime = info.ModTime()
	return nil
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
			skipped, terminated, skipErr := skipToNewline(reader)
			if skipErr != nil {
				return nil, 0, fmt.Errorf("usage ledger %s: %w", name, skipErr)
			}
			if !terminated {
				return out, consumed, nil
			}
			consumed += int64(len(line)) + skipped
			continue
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

func skipToNewline(reader *bufio.Reader) (int64, bool, error) {
	var skipped int64
	for {
		chunk, err := reader.ReadSlice('\n')
		skipped += int64(len(chunk))
		switch {
		case err == nil:
			return skipped, true, nil
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			return skipped, false, nil
		default:
			return 0, false, err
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
