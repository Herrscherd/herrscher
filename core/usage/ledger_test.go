package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func discardLog() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func testNow() time.Time {
	return time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
}

func clock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

func TestLedgerAppendWritesOneFilePerDay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	records := []Record{
		{Time: testNow(), Session: "a", Model: "opal", In: 1},
		{Time: testNow().Add(-24 * time.Hour), Session: "b", Model: "hazel", Out: 2},
		{Time: testNow(), Session: "a", Model: "hazel", Cost: 0.5},
	}
	if err := ledger.Append(t.Context(), records); err != nil {
		t.Fatalf("Append: %v", err)
	}
	for _, name := range []string{"2026-11-08.jsonl", "2026-11-07.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing daily file %s: %v", name, err)
		}
	}
	got, err := ledger.Records(Range7d)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if len(got) != len(records) {
		t.Fatalf("Records returned %d, want %d", len(got), len(records))
	}
}

func TestLedgerAppendEmptyWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	if err := (Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}).Append(t.Context(), nil); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory created for no records: %v", err)
	}
}

func TestLedgerPruneRemovesOnlyFilesPastRetention(t *testing.T) {
	dir := t.TempDir()
	old := testNow().Add(-Retention - 48*time.Hour)
	kept := testNow().Add(-Retention + 48*time.Hour)
	for _, at := range []time.Time{old, kept} {
		if err := os.WriteFile(filepath.Join(dir, fileName(at)), []byte("{}\n"), fileMode); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := (Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}).Prune(); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName(old))); !os.IsNotExist(err) {
		t.Errorf("old file kept: %v", err)
	}
	for _, name := range []string{fileName(kept), "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s removed: %v", name, err)
		}
	}
}

func TestLedgerRecordsMissingDirIsEmpty(t *testing.T) {
	ledger := Ledger{Dir: filepath.Join(t.TempDir(), "absent"), Now: clock(testNow()), Log: discardLog()}
	got, err := ledger.Records(Range30d)
	if err != nil || len(got) != 0 {
		t.Fatalf("Records = %v, %v; want none and no error", got, err)
	}
}

func TestLedgerRecordsSkipsBadLinesAndOutsideWindow(t *testing.T) {
	dir := t.TempDir()
	body := `{"time":"2026-11-08T10:00:00Z","vendor":"banyan","model":"opal","in":3}
not json
{"time":"2026-11-08T11:00:00Z","vendor":"cedar","model":"gum","in":4}
{"time":"2026-11-07T08:00:00Z","vendor":"banyan","model":"opal","in":5}
`
	if err := os.WriteFile(filepath.Join(dir, "2026-11-08.jsonl"), []byte(body), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	got, err := ledger.Records(Range24h)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Records returned %d, want the 2 decodable lines of the window, the day before dropped", len(got))
	}
}

func TestLedgerAppendPrunesFilesPastRetention(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "2026-01-01.jsonl")
	if err := os.WriteFile(old, []byte(`{"in":1}`+"\n"), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Model: "opal", In: 1}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("file past retention still there: %v", err)
	}
}

func TestLedgerRecordsKeepsTheReadableDaysBesideATruncatedOne(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow().Add(-time.Hour), Session: "s1", Model: "opal"}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	file, err := os.Create(filepath.Join(dir, "2026-11-07.jsonl"))
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err = file.Truncate(maxLedgerFile + 1); err != nil {
		t.Fatalf("grow: %v", err)
	}
	if err = file.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if !errors.Is(err, ErrLedgerTruncated) {
		t.Fatalf("Records error = %v, want ErrLedgerTruncated", err)
	}
	if len(got) != 1 || got[0].Model != "opal" {
		t.Fatalf("Records = %+v, want the one record of the readable day", got)
	}
}

func TestLedgerRecordsSkipsAnOversizedLineOfADay(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	if err := ledger.Append(t.Context(), []Record{
		{Time: testNow().AddDate(0, 0, -1), Session: "s1", Model: "opal"},
		{Time: testNow().Add(-time.Hour), Session: "s2", Model: "spruce"},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	unreadable := filepath.Join(dir, testNow().AddDate(0, 0, -3).Format(time.DateOnly)+".jsonl")
	if err := os.WriteFile(unreadable, []byte(strings.Repeat("x", maxLedgerLine+1)), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	got, err := ledger.Records(Range7d)
	if err != nil {
		t.Fatalf("Records error = %v, want the interrupted line skipped without an error", err)
	}
	if len(got) != 2 || got[0].Model != "opal" || got[1].Model != "spruce" {
		t.Fatalf("Records = %+v, want the records of both days around the oversized line", got)
	}
}

func TestLedgerAppendStartsOnANewLineAfterAnUnterminatedLine(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	path := filepath.Join(dir, fileName(testNow()))
	partial := `{"time":"2026-11-08T11:00:00Z","session":"a"`
	if err := os.WriteFile(path, []byte(partial), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "b", In: 2}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 1 || got[0].Session != "b" {
		t.Fatalf("Records = %+v, %v; want only the appended b, the interrupted a skipped", got, err)
	}
}

func TestLedgerAppendAddsNoLineBreakAfterATerminatedLine(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	path := filepath.Join(dir, fileName(testNow()))
	seed := `{"time":"2026-11-08T11:00:00Z","session":"a"}` + "\n"
	if err := os.WriteFile(path, []byte(seed), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	record := Record{Time: testNow(), Session: "b", In: 2}
	if err := ledger.Append(t.Context(), []Record{record}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	line, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if want := seed + string(line) + "\n"; string(got) != want {
		t.Fatalf("file = %q, want %q: no blank line between the records", got, want)
	}
}

func TestLedgerAppendKeepsOnlyDayFilesInTheLedgerDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	if err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "a", In: 1}}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ledger directory holds %d entries, want only the day file", len(entries))
	}
	for _, entry := range entries {
		if _, ok := dayOf(entry.Name()); !ok || entry.IsDir() {
			t.Errorf("%s in the ledger directory, want only day files", entry.Name())
		}
	}
}

func TestLedgerAppendWaitsForTheDayLock(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	if err := os.MkdirAll(ledger.lockDir(), dirMode); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	lockRoot, err := os.OpenRoot(ledger.lockDir())
	if err != nil {
		t.Fatalf("open lock dir: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := lockRoot.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	release, err := filelock.AcquireIn(t.Context(), lockRoot, fileName(testNow())+lockExt)
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "b", In: 2}}) }()
	select {
	case err := <-done:
		t.Fatalf("Append returned %v while another holder had the day lock, want it to wait", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := <-done; err != nil {
		t.Fatalf("Append after release: %v", err)
	}
}

func TestLedgerPruneRemovesTheLockOfAFilePastRetention(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	name := fileName(testNow().Add(-Retention - 48*time.Hour))
	if err := os.MkdirAll(dir, dirMode); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(ledger.lockDir(), dirMode); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ledger.lockDir(), name+lockExt), nil, fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := ledger.Prune(); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ledger.lockDir(), name+lockExt)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("lock of a file past retention still there: %v", err)
	}
}

func TestLedgerPruneRemovesAnOrphanLockPastRetention(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "usage")
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	name := fileName(testNow().Add(-Retention - 48*time.Hour))
	if err := os.MkdirAll(ledger.lockDir(), dirMode); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ledger.lockDir(), name+lockExt), nil, fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := ledger.Prune(); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ledger.lockDir(), name+lockExt)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("orphan lock past retention still there: %v", err)
	}
}

func TestLedgerAppendRefusesARecordTooLongForALineAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	path := filepath.Join(dir, fileName(testNow()))
	seed := `{"time":"2026-11-08T11:00:00Z","session":"a"}` + "\n"
	if err := os.WriteFile(path, []byte(seed), fileMode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	huge := Record{Time: testNow(), Session: "b", Model: strings.Repeat("m", maxLedgerLine)}
	err := ledger.Append(t.Context(), []Record{{Time: testNow(), Session: "c"}, huge})
	if !errors.Is(err, ErrRecordTooLong) {
		t.Fatalf("Append error = %v, want ErrRecordTooLong", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != seed {
		t.Fatalf("day file changed after a refused append:\n%q", got)
	}
}

func TestLedgerAppendAcceptsARecordThatFitsALineAndReadsItBack(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	base, err := json.Marshal(Record{Time: testNow(), Session: "b"})
	if err != nil {
		t.Fatal(err)
	}
	fits := Record{Time: testNow(), Session: "b", Model: strings.Repeat("m", maxLedgerLine-1-len(base))}
	if err = ledger.Append(t.Context(), []Record{fits}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 1 || got[0].Model != fits.Model {
		t.Fatalf("Records = %d records, %v; want the record of the largest size a line holds", len(got), err)
	}
}

func TestLedgerAppendRefusesARecordOneByteOverTheLargestLine(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	base, err := json.Marshal(Record{Time: testNow(), Session: "b"})
	if err != nil {
		t.Fatal(err)
	}
	over := Record{Time: testNow(), Session: "b", Model: strings.Repeat("m", maxLedgerLine-len(base))}
	if err := ledger.Append(t.Context(), []Record{over}); !errors.Is(err, ErrRecordTooLong) {
		t.Fatalf("Append error = %v, want ErrRecordTooLong for a line of %d bytes plus its newline", err, maxLedgerLine)
	}
}

func TestLedgerWarnsOnTheInjectedLoggerForADayItCannotRead(t *testing.T) {
	dir := t.TempDir()
	now := testNow()
	if err := os.Mkdir(filepath.Join(dir, fileName(now)), dirMode); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	ledger := Ledger{Dir: dir, Now: clock(now), Log: slog.New(slog.NewTextHandler(&logs, nil))}
	if _, err := ledger.Records(Range7d); err == nil {
		t.Fatal("Records over a day that cannot be read returned no error")
	}
	if !strings.Contains(logs.String(), "day left out") {
		t.Fatalf("the warning did not reach the injected logger: %q", logs.String())
	}
}
