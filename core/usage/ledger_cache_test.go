package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDayCacheReadsOnlyTheAppendedLines(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "a", In: 1}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 {
		t.Fatalf("Records = %d, %v; want 1", len(got), err)
	}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "b", In: 2}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 2 || got[1].Session != "b" {
		t.Fatalf("Records after append = %+v, %v; want a then b", got, err)
	}
}

func TestDayCacheRereadsAFileRewrittenShorter(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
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

func TestDayCacheKeepsDecodedRecordsWhenTheirPrefixIsRewrittenAtTheSameSize(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
	path := filepath.Join(dir, fileName(testNow()))
	line := func(session string) string {
		return `{"time":"2026-11-08T11:00:00Z","session":"` + session + `"}` + "\n"
	}
	if err := os.WriteFile(path, []byte(line("a")), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := ledger.Records(Range24h); err != nil {
		t.Fatalf("first read: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if err = os.WriteFile(path, []byte(line("z")), fileMode); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if err = os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	appended, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, fileMode)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err = appended.WriteString(line("c")); err != nil {
		t.Fatalf("append: %v", err)
	}
	if err = appended.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 2 || got[0].Session != "a" || got[1].Session != "c" {
		t.Fatalf("Records = %+v, %v; want the decoded a then the appended c, not the rewritten prefix", got, err)
	}
}

func TestDayCacheKeepsAnUnterminatedLineForLater(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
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
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
	records := []Record{{Time: testNow().Add(-30 * time.Hour), Session: "old"}, {Time: testNow(), Session: "new"}}
	if err := ledger.Append(t.Context(), records); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if got, err := ledger.Records(Range7d); err != nil || len(got) != 2 {
		t.Fatalf("7d = %d records, %v; want 2", len(got), err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 1 || got[0].Session != "new" {
		t.Fatalf("24h = %+v, %v; want only new", got, err)
	}
}

func TestDayCacheReadsTheRecordAppendedAfterAnUnterminatedLine(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog(), Days: &DayCache{}}
	path := filepath.Join(dir, fileName(testNow()))
	partial := `{"time":"2026-11-08T11:00:00Z","session":"a"`
	if err := os.WriteFile(path, []byte(partial), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if got, err := ledger.Records(Range24h); err != nil || len(got) != 0 {
		t.Fatalf("first read = %d records, %v; want 0", len(got), err)
	}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "b", In: 2}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 1 || got[0].Session != "b" {
		t.Fatalf("Records after append = %+v, %v; want only b", got, err)
	}
}

func TestDecodeLinesSkipsAnOversizedLineAndReadsTheRest(t *testing.T) {
	first := `{"time":"2026-11-08T11:00:00Z","session":"a"}` + "\n"
	last := `{"time":"2026-11-08T12:00:00Z","session":"b"}` + "\n"
	input := first + strings.Repeat("x", maxLedgerLine+1) + "\n" + last
	got, consumed, err := decodeLines(strings.NewReader(input), "day.jsonl")
	if err != nil {
		t.Fatalf("decodeLines: %v", err)
	}
	if len(got) != 2 || got[0].Session != "a" || got[1].Session != "b" {
		t.Fatalf("records = %+v, want a and b around the oversized line", got)
	}
	if consumed != int64(len(input)) {
		t.Fatalf("consumed = %d, want %d: the oversized line is skipped once", consumed, len(input))
	}
}

func TestDecodeLinesLeavesAnOversizedUnterminatedTailForTheNextRead(t *testing.T) {
	first := `{"time":"2026-11-08T11:00:00Z","session":"a"}` + "\n"
	input := first + strings.Repeat("x", maxLedgerLine+1)
	got, consumed, err := decodeLines(strings.NewReader(input), "day.jsonl")
	if err != nil {
		t.Fatalf("decodeLines: %v", err)
	}
	if len(got) != 1 || got[0].Session != "a" {
		t.Fatalf("records = %+v, want only a", got)
	}
	if consumed != int64(len(first)) {
		t.Fatalf("consumed = %d, want %d: the unterminated tail is read again once its line ends", consumed, len(first))
	}
}
