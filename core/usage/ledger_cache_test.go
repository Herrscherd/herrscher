package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDayCacheReadsOnlyTheAppendedLines(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Days: &DayCache{}}
	if err := ledger.Append([]Record{{Time: testNow(), Session: "a", In: 1}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 {
		t.Fatalf("Records = %d, %v; want 1", len(got), err)
	}
	if err := ledger.Append([]Record{{Time: testNow(), Session: "b", In: 2}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 2 || got[1].Session != "b" {
		t.Fatalf("Records after append = %+v, %v; want a then b", got, err)
	}
}

func TestDayCacheRereadsAFileRewrittenShorter(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Days: &DayCache{}}
	path := filepath.Join(dir, fileName(testNow()))
	write := func(content string) {
		if err := os.WriteFile(path, []byte(content), fileMode); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	write(`{"time":"2026-11-08T11:00:00Z","session":"long-session-name"}` + "\n")
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 {
		t.Fatalf("first read = %d records, %v; want 1", len(got), err)
	}
	write(`{"time":"2026-11-08T11:00:00Z","session":"b"}` + "\n")
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 1 || got[0].Session != "b" {
		t.Fatalf("read after rewrite = %+v, %v; want only b", got, err)
	}
}

func TestDayCacheKeepsAnUnterminatedLineForLater(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Days: &DayCache{}}
	path := filepath.Join(dir, fileName(testNow()))
	line := `{"time":"2026-11-08T11:00:00Z","session":"a"}`
	if err := os.WriteFile(path, []byte(line[:20]), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 0 {
		t.Fatalf("half-written line read as %d records, %v; want 0", len(got), err)
	}
	if err := os.WriteFile(path, []byte(line+"\n"), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 {
		t.Fatalf("completed line read as %d records, %v; want 1", len(got), err)
	}
}

func TestDayCacheFiltersByTheAskedPeriod(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Days: &DayCache{}}
	records := []Record{{Time: testNow().Add(-30 * time.Hour), Session: "old"}, {Time: testNow(), Session: "new"}}
	if err := ledger.Append(records); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got, err := ledger.Records(Range7d); err != nil || len(got) != 2 {
		t.Fatalf("7d = %d records, %v; want 2", len(got), err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 || got[0].Session != "new" {
		t.Fatalf("24h = %+v, %v; want only new", got, err)
	}
}
