package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func totals(view TranscriptView) (int64, int64) {
	var in, out int64
	for index := range view.Records {
		in += view.Records[index].In
		out += view.Records[index].Out
	}
	return in, out
}

func TestTallyAddsTheEventsOfOneHourSessionAndModel(t *testing.T) {
	tallies := newTally(fakeKind, "pro", nil)
	at := time.Date(2026, 11, 8, 10, 5, 0, 0, time.UTC)
	tallies.add(contracts.TokenEvent{At: at, Session: "s", Model: "m", In: 1})
	tallies.add(contracts.TokenEvent{At: at.Add(20 * time.Minute), Session: "s", Model: "m", Out: 2})
	tallies.add(contracts.TokenEvent{At: at, Session: "s", Model: "m"})
	tallies.add(contracts.TokenEvent{At: at.Add(time.Hour), Session: "s", Model: "m", In: 4})
	if len(tallies.records) != 2 || tallies.records[0].In != 1 || tallies.records[0].Out != 2 || tallies.records[0].Account != "pro" {
		t.Fatalf("records = %+v", tallies.records)
	}
}

func TestTallyKeepsTheRequestsPastALongContextApart(t *testing.T) {
	tallies := newTally(fakeKind, "pro", nil)
	at := time.Date(2026, 11, 8, 10, 5, 0, 0, time.UTC)
	tallies.add(contracts.TokenEvent{At: at, Session: "s", Model: "m", In: 10, CacheRead: 150_000})
	tallies.add(contracts.TokenEvent{At: at, Session: "s", Model: "m", In: 10, CacheRead: 210_000})
	tallies.add(contracts.TokenEvent{At: at, Session: "s", Model: "m", In: 10, CacheRead: 199_990})
	if len(tallies.records) != 2 || tallies.records[0].LongTier != 128_000 || tallies.records[1].LongTier != 200_000 {
		t.Fatalf("records = %+v", tallies.records)
	}
	if tallies.records[0].CacheRead != 349_990 || tallies.records[1].CacheRead != 210_000 {
		t.Fatalf("records = %+v", tallies.records)
	}
}

func writeTranscript(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendTranscript(t *testing.T, path, line string) {
	t.Helper()
	handle, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := handle.WriteString(line + "\n")
	if err := errors.Join(writeErr, handle.Close()); err != nil {
		t.Fatal(err)
	}
}

func stampTranscript(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestScanTranscriptLeavesAPartialLineForTheNextScan(t *testing.T) {
	var lines []string
	consumed, err := scanTranscript(context.Background(), strings.NewReader("one\ntwo\nthr"), func(line []byte) { lines = append(lines, string(line)) })
	if err != nil {
		t.Fatal(err)
	}
	if consumed != int64(len("one\ntwo\n")) || len(lines) != 2 || lines[1] != "two\n" {
		t.Fatalf("consumed = %d, lines = %q", consumed, lines)
	}
}

func TestScanTranscriptJoinsALineLongerThanTheBuffer(t *testing.T) {
	long := strings.Repeat("x", transcriptBuffer*2) + "\n"
	var visited int
	consumed, err := scanTranscript(context.Background(), strings.NewReader(long+"end\n"), func(line []byte) { visited += len(line) })
	if err != nil {
		t.Fatal(err)
	}
	if consumed != int64(len(long)+len("end\n")) || visited != len(long)+len("end\n") {
		t.Fatalf("consumed = %d, visited = %d", consumed, visited)
	}
}

func TestScanTranscriptSkipsALineLongerThanTheLimitAndReadsOn(t *testing.T) {
	source := io.MultiReader(
		strings.NewReader("one\n"),
		strings.NewReader(strings.Repeat("x", maxTranscriptLine)),
		strings.NewReader("\ntwo\n"),
	)
	var lines []string
	consumed, err := scanTranscript(context.Background(), source, func(line []byte) { lines = append(lines, string(line)) })
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "one\n" || lines[1] != "two\n" {
		t.Fatalf("lines = %q, want the two lines around the one too long", lines)
	}
	if want := int64(len("one\n") + maxTranscriptLine + len("\n") + len("two\n")); consumed != want {
		t.Fatalf("consumed = %d, want %d: the skipped line still counts as read", consumed, want)
	}
}

func TestScanTranscriptVisitsALineOfTheLimitWithItsNewline(t *testing.T) {
	source := io.MultiReader(&repeatedByte{left: maxTranscriptLine - 1}, strings.NewReader("\nend\n"))
	var visited []int
	if _, err := scanTranscript(context.Background(), source, func(line []byte) { visited = append(visited, len(line)) }); err != nil {
		t.Fatal(err)
	}
	if len(visited) != 2 || visited[0] != maxTranscriptLine || visited[1] != len("end\n") {
		t.Fatalf("visited lines of %v bytes, want a line of %d bytes then one of 4", visited, maxTranscriptLine)
	}
}

func TestScanTranscriptSkipsALineOneByteOverTheLimit(t *testing.T) {
	source := io.MultiReader(&repeatedByte{left: maxTranscriptLine}, strings.NewReader("\nend\n"))
	var visited []int
	if _, err := scanTranscript(context.Background(), source, func(line []byte) { visited = append(visited, len(line)) }); err != nil {
		t.Fatal(err)
	}
	if len(visited) != 1 || visited[0] != len("end\n") {
		t.Fatalf("visited lines of %v bytes, want only the line of 4 bytes after the one too long", visited)
	}
}

type repeatedByte struct {
	left int
}

func (r *repeatedByte) Read(buf []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	n := min(len(buf), r.left)
	for i := range n {
		buf[i] = 'x'
	}
	r.left -= n
	return n, nil
}

func TestTranscriptIndexCountsAKeyOnceAcrossTranscripts(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	first := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	second := filepath.Join(home, fakeTranscripts, "p", "b"+fileExt)
	writeTranscript(t, first, "k1 4", "k2 2")
	writeTranscript(t, second, "k1 9", "- 3")
	stampTranscript(t, first, written)
	stampTranscript(t, second, written)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: func() time.Time { return written.Add(time.Hour) }}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if in, _ := totals(index.View(written.Add(-24 * time.Hour))); in != 4+2+3 {
		t.Fatalf("input tokens = %d, want the key k1 counted once, from the first transcript", in)
	}
}

func TestTranscriptIndexReadsOnlyTheNewLinesAndSkipsALinkedHome(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	transcript := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	writeTranscript(t, transcript, "k1 1")
	stampTranscript(t, transcript, written)
	if err := os.Symlink(home, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return written.Add(12 * time.Hour) }
	sources := []TranscriptSource{
		{Vendor: fakeKind, Account: "pro", Home: home},
		{Vendor: fakeKind, Account: "perso", Home: filepath.Join(root, "linked")},
	}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: now}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	appendTranscript(t, transcript, "k2 2")
	stampTranscript(t, transcript, written.Add(time.Minute))
	reopened := &TranscriptIndex{Path: index.Path, Now: now}
	if err := reopened.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	view := reopened.View(written.Add(-24 * time.Hour))
	if in, _ := totals(view); in != 3 {
		t.Fatalf("input tokens = %d, want both lines once", in)
	}
	for _, record := range view.Records {
		if record.Account != "pro" {
			t.Fatalf("record of %q, want the first source only", record.Account)
		}
	}
	if !view.Covered[AccountKey{Vendor: fakeKind, Account: "pro"}] || view.Covered[AccountKey{Vendor: fakeKind, Account: "perso"}] || !view.Scanned {
		t.Fatalf("covered = %v, scanned = %v", view.Covered, view.Scanned)
	}
}

func TestTranscriptIndexResumesItsStateBetweenScans(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	transcript := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return written.Add(time.Hour) }
	writeTranscript(t, transcript, "a 1", "b 2")
	stampTranscript(t, transcript, written)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: now}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	appendTranscript(t, transcript, "c 3")
	stampTranscript(t, transcript, written.Add(time.Minute))
	reopened := &TranscriptIndex{Path: index.Path, Now: now}
	if err := reopened.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	in, out := totals(reopened.View(written.Add(-24 * time.Hour)))
	if in != 6 || out != 0+1+2 {
		t.Fatalf("in = %d, out = %d, want the reader state carried over: in 6, out 3", in, out)
	}
}

func TestTranscriptIndexRefusesACorruptStateWithATypedError(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	dir := filepath.Join(home, fakeTranscripts, "p")
	transcript := filepath.Join(dir, "a"+fileExt)
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return written.Add(time.Hour) }
	writeTranscript(t, transcript, "a 1")
	stampTranscript(t, transcript, written)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: now}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	file := indexedFile(t, index, dir, "a"+fileExt)
	file.State = json.RawMessage(`{"lines":`)
	appendTranscript(t, transcript, "b 2")
	stampTranscript(t, transcript, written.Add(time.Minute))
	opened, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := opened.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := index.readFile(context.Background(), opened, "a"+fileExt, filepath.Join(resolved, "a"+fileExt), file)
	if !errors.Is(readErr, contracts.ErrTranscriptState) {
		t.Fatalf("readFile = %v, want a typed transcript state error", readErr)
	}
	var warnings bytes.Buffer
	index.Log = slog.New(slog.NewTextHandler(&warnings, nil))
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if view := index.View(written.Add(-24 * time.Hour)); view.Unreadable != 1 {
		t.Fatalf("unreadable = %d, want the corrupt transcript reported", view.Unreadable)
	}
	if !strings.Contains(warnings.String(), "level=WARN") || !strings.Contains(warnings.String(), contracts.ErrTranscriptState.Error()) {
		t.Fatalf("warnings = %q, want the typed transcript state error logged", warnings.String())
	}
}

func TestTranscriptIndexReadsAgainATruncatedTranscriptFromItsStart(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	transcript := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return written.Add(time.Hour) }
	writeTranscript(t, transcript, "a 1", "b 2", "c 4")
	stampTranscript(t, transcript, written)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: now}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, transcript, "- 1", "z 9")
	stampTranscript(t, transcript, written.Add(time.Minute))
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if in, _ := totals(index.View(written.Add(-24 * time.Hour))); in != 1+9 {
		t.Fatalf("input tokens = %d, want the rewritten transcript read from its start", in)
	}
}

func TestTranscriptIndexSavesOnlyWhatChanged(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	transcript := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	writeTranscript(t, transcript, "k1 1")
	stampTranscript(t, transcript, written)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: func() time.Time { return written.Add(time.Hour) }}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(index.Path); err != nil {
		t.Fatal(err)
	}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(index.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("index written again with nothing new: %v", err)
	}
}

func TestTranscriptIndexForgetsWhatIsPastTheRetention(t *testing.T) {
	registerFakeBackend(t)
	forgetsPastTheRetention(t, t.TempDir())
}

func TestTranscriptIndexForgetsWhatIsPastTheRetentionBehindASymlink(t *testing.T) {
	registerFakeBackend(t)
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	forgetsPastTheRetention(t, link)
}

func forgetsPastTheRetention(t *testing.T, root string) {
	t.Helper()
	home := filepath.Join(root, "pro")
	transcript := filepath.Join(home, fakeTranscripts, "p", "a"+fileExt)
	now := time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC).Add(Retention + 24*time.Hour)
	writeTranscript(t, transcript, "k1 1")
	stampTranscript(t, transcript, now)
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: func() time.Time { return now }}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	file := indexedFile(t, index, filepath.Join(home, fakeTranscripts), filepath.Join("p", "a"+fileExt))
	if len(index.seen) != 0 || len(file.Records) != 0 {
		t.Fatalf("seen = %d keys, records = %d, want both pruned past the retention", len(index.seen), len(file.Records))
	}
}

func TestTranscriptIndexSkipsAnUnreadableFileAndDropsAnUncoveredAccount(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return written.Add(time.Hour) }
	homes := []string{filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")}
	shut := filepath.Join(homes[2], fakeTranscripts)
	if err := os.MkdirAll(shut, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(shut, 0o700); err != nil {
			t.Error(err)
		}
	})
	locked := filepath.Join(homes[0], fakeTranscripts, "p", "locked"+fileExt)
	writeTranscript(t, locked, "k1 1")
	writeTranscript(t, filepath.Join(homes[0], fakeTranscripts, "p", "open"+fileExt), "k2 2")
	writeTranscript(t, filepath.Join(homes[1], fakeTranscripts, "p", "b"+fileExt), "k3 3")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	sources := []TranscriptSource{
		{Vendor: fakeKind, Account: "a", Home: homes[0]},
		{Vendor: fakeKind, Account: "b", Home: homes[1]},
		{Vendor: fakeKind, Account: "c", Home: homes[2]},
	}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: now}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if view := index.View(written.Add(-24 * time.Hour)); len(view.Records) != 2 || view.Unreadable != 2 || !view.Scanned {
		t.Fatalf("records = %d, unreadable = %d, scanned = %v", len(view.Records), view.Unreadable, view.Scanned)
	}
	if err := index.Scan(context.Background(), sources[1:2]); err != nil {
		t.Fatal(err)
	}
	for _, record := range index.View(written.Add(-24 * time.Hour)).Records {
		if record.Account != "b" {
			t.Fatalf("record of %q counted once no source covers it", record.Account)
		}
	}
}

func indexedFile(t *testing.T, index *TranscriptIndex, dir, name string) *transcriptFile {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(resolved, name)
	file, ok := index.byResolvedPath[key]
	if !ok {
		t.Fatalf("%s is not indexed under %s", name, key)
	}
	return file
}

func TestTranscriptIndexCountsAnUnreadableSubdirectory(t *testing.T) {
	registerFakeBackend(t)
	root := t.TempDir()
	home := filepath.Join(root, "pro")
	written := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	writeTranscript(t, filepath.Join(home, fakeTranscripts, "open", "a"+fileExt), "k1 1")
	shut := filepath.Join(home, fakeTranscripts, "shut")
	if err := os.MkdirAll(shut, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(shut, 0o700); err != nil {
			t.Error(err)
		}
	})
	sources := []TranscriptSource{{Vendor: fakeKind, Account: "pro", Home: home}}
	index := &TranscriptIndex{Path: filepath.Join(root, "index.json"), Now: func() time.Time { return written.Add(time.Hour) }}
	if err := index.Scan(context.Background(), sources); err != nil {
		t.Fatal(err)
	}
	if view := index.View(written.Add(-24 * time.Hour)); len(view.Records) != 1 || view.Unreadable != 1 || !view.Scanned {
		t.Fatalf("records = %d, unreadable = %d, scanned = %v", len(view.Records), view.Unreadable, view.Scanned)
	}
}
