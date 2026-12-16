package usage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRecordsFromLocalMidnightKeepsTheRecordAtMidnightAndDropsTheOneBefore(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	midnight := time.Date(2026, time.December, 16, 0, 0, 0, 0, zone)
	beforeMidnight := midnight.Add(-time.Nanosecond)
	now := midnight.Add(time.Hour)
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(now), Location: zone, Log: discardLog(), Days: &DayCache{}}
	if err := ledger.Append(t.Context(), []Record{
		{Time: beforeMidnight, Session: "yesterday", In: 1},
		{Time: midnight, Session: "today", In: 2},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.RecordsFrom(DayStart(ledger.LocalNow()))
	if err != nil {
		t.Fatalf("RecordsFrom: %v", err)
	}
	if len(got) != 1 || got[0].Session != "today" {
		t.Fatalf("RecordsFrom(local midnight) = %+v, want only the record at midnight", got)
	}
}
