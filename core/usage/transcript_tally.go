package usage

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func emptyEvent(event contracts.TokenEvent) bool {
	return event.In+event.Out+event.CacheRead+event.CacheCreate == 0
}

func contextBand(event contracts.TokenEvent) int64 {
	context := event.In + event.CacheRead + event.CacheCreate
	var band int64
	for _, threshold := range contextThresholds() {
		if context > threshold {
			band = threshold
		}
	}
	return band
}

type tallyKey struct {
	hour     int64
	session  string
	model    string
	fast     bool
	longTier int64
}

type tally struct {
	vendor  string
	account string
	records []Record
	index   map[tallyKey]int
}

func newTally(vendor, account string, records []Record) *tally {
	index := make(map[tallyKey]int, len(records))
	for at := range records {
		index[keyOf(records[at])] = at
	}
	return &tally{vendor: vendor, account: account, records: records, index: index}
}

func keyOf(record Record) tallyKey {
	return tallyKey{hour: record.Time.Unix(), session: record.Session, model: record.Model, fast: record.Fast, longTier: record.LongTier}
}

func (t *tally) add(event contracts.TokenEvent) {
	if emptyEvent(event) {
		return
	}
	hour := event.At.UTC().Truncate(time.Hour)
	longTier := contextBand(event)
	key := tallyKey{hour: hour.Unix(), session: event.Session, model: event.Model, fast: event.Fast, longTier: longTier}
	slot, ok := t.index[key]
	if !ok {
		slot = len(t.records)
		t.index[key] = slot
		t.records = append(t.records, Record{Time: hour, Session: event.Session, Vendor: t.vendor, Account: t.account, Model: event.Model, Fast: event.Fast, LongTier: longTier})
	}
	record := &t.records[slot]
	record.In += event.In
	record.Out += event.Out
	record.CacheRead += event.CacheRead
	record.CacheCreate += event.CacheCreate
	record.CacheCreateHour += event.CacheWriteLong
}
