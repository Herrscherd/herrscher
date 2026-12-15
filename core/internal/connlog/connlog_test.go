package connlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

type entry struct {
	Seq     int    `json:"seq"`
	Padding string `json:"padding,omitempty"`
}

func openStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "journals")
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return store, dir
}

func appendAll(t *testing.T, store *Store, connection string, records ...any) {
	t.Helper()
	for _, record := range records {
		if _, err := store.Append(connection, record); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
}

func decodeSeqs(t *testing.T, records []json.RawMessage) []int {
	t.Helper()
	seqs := make([]int, 0, len(records))
	for _, raw := range records {
		var decoded entry
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("record %s is not JSON: %v", raw, err)
		}
		seqs = append(seqs, decoded.Seq)
	}
	return seqs
}

func TestReadReturnsRecordsInWrittenOrder(t *testing.T) {
	store, _ := openStore(t)
	appendAll(t, store, "provider:arbor", entry{Seq: 1}, entry{Seq: 2}, entry{Seq: 3})

	records, _, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Fatalf("read %v, want [1 2 3]", got)
	}
}

func TestReadKeepsTheLastLimitRecords(t *testing.T) {
	store, _ := openStore(t)
	appendAll(t, store, "provider:arbor", entry{Seq: 1}, entry{Seq: 2}, entry{Seq: 3})

	records, _, err := store.Read("provider:arbor", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("read %v with limit 2, want [2 3]", got)
	}
}

func TestUnknownConnectionReadsEmpty(t *testing.T) {
	store, _ := openStore(t)

	records, _, err := store.Read("provider:never", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("read %d records of an unknown connection", len(records))
	}
}

func TestJournalsArePrivate(t *testing.T) {
	store, dir := openStore(t)
	appendAll(t, store, "provider:arbor", entry{Seq: 1})

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mode := dirInfo.Mode().Perm(); mode != 0o700 {
		t.Fatalf("directory mode %o, want 0700", mode)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("journal directory holds %d files (%v), want 1", len(files), err)
	}
	fileInfo, err := files[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if mode := fileInfo.Mode().Perm(); mode != 0o600 {
		t.Fatalf("journal mode %o, want 0600", mode)
	}
}

func TestHostileConnectionNamesStayInsideTheDirectory(t *testing.T) {
	store, dir := openStore(t)
	outside := filepath.Dir(dir)
	for _, connection := range []string{"../escape", "a/b", "gateway:..", "provider:arbor"} {
		appendAll(t, store, connection, entry{Seq: 1})
	}

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("directory holds %d journals, want 4", len(files))
	}
	for _, file := range files {
		if strings.ContainsAny(file.Name(), "/") {
			t.Fatalf("journal name %q holds a separator", file.Name())
		}
	}
	if _, statErr := os.Stat(filepath.Join(outside, "escape.jsonl")); statErr == nil {
		t.Fatal("a journal escaped the directory")
	}
	records, _, err := store.Read("../escape", 0)
	if err != nil || len(records) != 1 {
		t.Fatalf("read of a hostile name returned %d records (%v), want 1", len(records), err)
	}
}

func TestJournalRotatesOnceAndKeepsOneGeneration(t *testing.T) {
	store, dir := openStore(t)
	padding := strings.Repeat("x", 400<<10)
	appendAll(
		t, store, "provider:arbor",
		entry{Seq: 1, Padding: padding},
		entry{Seq: 2, Padding: padding},
		entry{Seq: 3, Padding: padding},
		entry{Seq: 4, Padding: padding},
	)

	names := make(map[string]bool)
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		names[file.Name()] = true
	}
	if len(files) != 2 || !names["provider%3Aarbor.jsonl"] || !names["provider%3Aarbor.jsonl.1"] {
		t.Fatalf("journal files %v, want the current journal and one rotated generation", names)
	}

	records, _, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); len(got) != 4 || got[0] != 1 || got[3] != 4 {
		t.Fatalf("read %v across the rotation, want [1 2 3 4]", got)
	}
}

func TestSecondRotationDropsTheOldestGeneration(t *testing.T) {
	store, _ := openStore(t)
	padding := strings.Repeat("x", 400<<10)
	entries := make([]any, 0, 8)
	for seq := 1; seq <= 8; seq++ {
		entries = append(entries, entry{Seq: seq, Padding: padding})
	}
	appendAll(t, store, "provider:arbor", entries...)

	records, _, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatal(err)
	}
	seqs := decodeSeqs(t, records)
	if len(seqs) >= 8 || seqs[len(seqs)-1] != 8 {
		t.Fatalf("read %v, want the newest records only after a second rotation", seqs)
	}
	if seqs[0] == 1 {
		t.Fatalf("read %v kept the oldest generation past its rotation", seqs)
	}
}

func TestReadSkipsATruncatedLineLeftByACrash(t *testing.T) {
	store, _ := openStore(t)
	path := store.path("provider:arbor")
	journal := []byte(`{"seq":1}` + "\n" + `{"seq":2,"padd` + "\n" + `{"seq":3}` + "\n")
	if err := os.WriteFile(path, journal, fileMode); err != nil {
		t.Fatal(err)
	}

	records, _, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatalf("Read: %v, want the truncated line skipped", err)
	}
	if got := decodeSeqs(t, records); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("read %v, want [1 3]", got)
	}
}

func TestAppendAfterATruncatedLineStartsANewLine(t *testing.T) {
	store, _ := openStore(t)
	path := store.path("provider:arbor")
	if err := os.WriteFile(path, []byte(`{"seq":1}`+"\n"+`{"seq":2,"padd`), fileMode); err != nil {
		t.Fatal(err)
	}
	appendAll(t, store, "provider:arbor", entry{Seq: 3})

	records, _, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("read %v, want [1 3]", got)
	}
}

func TestHasCallsReportsWhetherAnyRecordWasWritten(t *testing.T) {
	const connection = "provider:arbor"
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{name: "absent journal", want: false},
		{name: "empty current journal", files: map[string]string{"": ""}, want: false},
		{name: "current journal of blanks only", files: map[string]string{"": " \n\t\n"}, want: false},
		{name: "current journal with a call", files: map[string]string{"": "{\"seq\":1}\n"}, want: true},
		{name: "only the rotated generation", files: map[string]string{".1": "{\"seq\":1}\n"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := openStore(t)
			for suffix, content := range tt.files {
				if err := os.WriteFile(store.path(connection)+suffix, []byte(content), fileMode); err != nil {
					t.Fatal(err)
				}
			}
			got, err := store.HasCalls(connection)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("HasCalls = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHasCallsIgnoresATruncatedOnlyLine(t *testing.T) {
	store, _ := openStore(t)
	if err := os.WriteFile(store.path("provider:arbor"), []byte(`{"seq":1,"ver`), fileMode); err != nil {
		t.Fatal(err)
	}

	got, err := store.HasCalls("provider:arbor")
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("HasCalls = true for a journal whose only line is truncated, want false")
	}
}

func TestHasCallsIgnoresJournalsHoldingOnlyLinesTooLong(t *testing.T) {
	store, _ := openStore(t)
	journal := strings.Repeat("a", jsonl.MaxRecordLine+1) + "\n" + strings.Repeat("b", jsonl.MaxRecordLine+1) + "\n"
	if err := os.WriteFile(store.path("provider:arbor"), []byte(journal), fileMode); err != nil {
		t.Fatal(err)
	}

	got, err := store.HasCalls("provider:arbor")
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("HasCalls = true for a journal whose lines are all too long to read, want false")
	}
	records, skipped, err := store.Read("provider:arbor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 || skipped != 2 {
		t.Fatalf("Read = %d records skipping %d lines, want none skipping 2", len(records), skipped)
	}
}

func TestHasCallsAnswersTrueWhenAValidRecordPrecedesALineTooLong(t *testing.T) {
	store, _ := openStore(t)
	journal := `{"seq":1}` + "\n" + strings.Repeat("a", 3<<20)
	if err := os.WriteFile(store.path("provider:arbor"), []byte(journal), fileMode); err != nil {
		t.Fatal(err)
	}

	got, err := store.HasCalls("provider:arbor")
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("HasCalls = false for a journal whose first line is a valid record, want true")
	}
}

func TestHasCallsAnswersTrueWhenAValidRecordFollowsALineTooLong(t *testing.T) {
	store, _ := openStore(t)
	journal := strings.Repeat("a", 3<<20) + "\n" + `{"seq":2}`
	if err := os.WriteFile(store.path("provider:arbor"), []byte(journal), fileMode); err != nil {
		t.Fatal(err)
	}

	got, err := store.HasCalls("provider:arbor")
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("HasCalls = false for a journal whose valid record follows a line too long, want true")
	}
}

func recordOfLineLength(t *testing.T, length int) entry {
	t.Helper()
	probe, err := json.Marshal(entry{Seq: 1, Padding: "x"})
	if err != nil {
		t.Fatal(err)
	}
	overhead := len(probe) - 1
	return entry{Seq: 1, Padding: strings.Repeat("x", length-1-overhead)}
}

func TestAppendRefusesARecordOneByteOverTheReadLimit(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	appendAll(t, store, connection, entry{Seq: 1})
	before, err := os.ReadFile(store.path(connection))
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Append(connection, recordOfLineLength(t, jsonl.MaxRecordLine+1))
	if !errors.Is(err, jsonl.ErrRecordTooLarge) {
		t.Fatalf("Append = %v, want jsonl.ErrRecordTooLarge", err)
	}
	after, err := os.ReadFile(store.path(connection))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("refused record changed the current journal")
	}
	if _, statErr := os.Stat(jsonl.Generation(store.path(connection), 1)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("refused record rotated the journal (stat: %v)", statErr)
	}
	records, _, err := store.Read(connection, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); len(got) != 1 || got[0] != 1 {
		t.Fatalf("read %v after a refused record, want [1]", got)
	}
}

func TestAppendAcceptsARecordAtTheReadLimitAndReadsItBack(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	appendAll(t, store, connection, recordOfLineLength(t, jsonl.MaxRecordLine), entry{Seq: 2})

	records, _, err := store.Read(connection, 0)
	if err != nil {
		t.Fatalf("Read: %v, want the record at the limit read back", err)
	}
	if got := decodeSeqs(t, records); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("read %v, want [1 2]", got)
	}
	if len(records[0]) != jsonl.MaxRecordLine-1 {
		t.Fatalf("record at the limit read back as %d bytes, want %d", len(records[0]), jsonl.MaxRecordLine-1)
	}
}

func TestReadSkipsALineTooLongToReadBack(t *testing.T) {
	tooLong := strings.Repeat("a", jsonl.MaxRecordLine+1)
	tests := []struct {
		name    string
		journal string
		want    []int
	}{
		{name: "at the start", journal: tooLong + "\n" + `{"seq":2}` + "\n" + `{"seq":3}` + "\n", want: []int{2, 3}},
		{name: "in the middle", journal: `{"seq":1}` + "\n" + tooLong + "\n" + `{"seq":3}` + "\n", want: []int{1, 3}},
		{name: "at the end", journal: `{"seq":1}` + "\n" + `{"seq":2}` + "\n" + tooLong + "\n", want: []int{1, 2}},
		{name: "at the end without a newline", journal: `{"seq":1}` + "\n" + tooLong, want: []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := openStore(t)
			if err := os.WriteFile(store.path("provider:arbor"), []byte(tt.journal), fileMode); err != nil {
				t.Fatal(err)
			}

			records, skipped, err := store.Read("provider:arbor", 0)
			if err != nil {
				t.Fatalf("Read: %v, want the line too long skipped", err)
			}
			if got := decodeSeqs(t, records); !slices.Equal(got, tt.want) {
				t.Fatalf("read %v, want %v", got, tt.want)
			}
			if skipped != 1 {
				t.Fatalf("skipped %d lines, want 1", skipped)
			}
		})
	}
}

func TestReadOfALineTooLongKeepsMemoryBounded(t *testing.T) {
	const lineLength = 32 << 20
	const maxAllocated = 16 << 20
	store, _ := openStore(t)
	journal := `{"seq":1}` + "\n" + strings.Repeat("a", lineLength) + "\n" + `{"seq":2}` + "\n"
	if err := os.WriteFile(store.path("provider:arbor"), []byte(journal), fileMode); err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	records, skipped, err := store.Read("provider:arbor", 0)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > maxAllocated {
		t.Fatalf("Read allocated %d bytes for a %d-byte line, want at most %d", allocated, lineLength, maxAllocated)
	}
	if got := decodeSeqs(t, records); !slices.Equal(got, []int{1, 2}) || skipped != 1 {
		t.Fatalf("read %v skipping %d lines, want [1 2] skipping 1", got, skipped)
	}
}

func TestSkippedLinesCountsTheLinesTooLongOfBothJournals(t *testing.T) {
	tooLong := strings.Repeat("a", jsonl.MaxRecordLine+1) + "\n"
	valid := `{"seq":1}` + "\n"
	tests := []struct {
		name    string
		rotated string
		current string
		want    int
	}{
		{name: "only in the rotated journal", rotated: valid + tooLong, current: valid, want: 1},
		{name: "only in the current journal", rotated: valid, current: tooLong + valid, want: 1},
		{name: "in both, the rotated journal holding more", rotated: tooLong + valid + tooLong, current: tooLong + valid, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := openStore(t)
			path := store.path("provider:arbor")
			if err := os.WriteFile(jsonl.Generation(path, 1), []byte(tt.rotated), fileMode); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tt.current), fileMode); err != nil {
				t.Fatal(err)
			}

			got, err := store.SkippedLines("provider:arbor")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("SkippedLines = %d, want %d", got, tt.want)
			}
		})
	}
}

const writeWaitLimit = 10 * time.Second

type heldRead struct {
	gate    chan struct{}
	outcome chan error
}

func holdRead(t *testing.T, store *Store, read func() error) *heldRead {
	t.Helper()
	held := &heldRead{gate: make(chan struct{}), outcome: make(chan error, 1)}
	entered := make(chan struct{}, 1)
	var once sync.Once
	store.checkpoint = func() {
		once.Do(func() {
			entered <- struct{}{}
			<-held.gate
		})
	}
	go func() {
		held.outcome <- read()
	}()
	select {
	case <-entered:
	case <-time.After(writeWaitLimit):
		t.Fatal("read never reached a journal part")
	}
	return held
}

func (h *heldRead) finish(t *testing.T) error {
	t.Helper()
	close(h.gate)
	select {
	case err := <-h.outcome:
		return err
	case <-time.After(writeWaitLimit):
		t.Fatal("held read did not return once released")
		return nil
	}
}

type appendOutcome struct {
	result jsonl.Appended
	err    error
}

func appendWhileReadHeld(t *testing.T, store *Store, record any) jsonl.Appended {
	t.Helper()
	const connection = "provider:arbor"
	appended := make(chan appendOutcome, 1)
	go func() {
		result, err := store.Append(connection, record)
		appended <- appendOutcome{result: result, err: err}
	}()
	select {
	case outcome := <-appended:
		if outcome.err != nil {
			t.Fatalf("Append: %v", outcome.err)
		}
		return outcome.result
	case <-time.After(writeWaitLimit):
		t.Fatal("Append waited for a read in progress")
		return jsonl.Appended{}
	}
}

func appendRaw(t *testing.T, store *Store, connection, content string) {
	t.Helper()
	file, err := os.OpenFile(store.path(connection), os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(content)
	if err = errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
}

type namedRead struct {
	name string
	run  func() error
}

func publicReads(store *Store, connection string) []namedRead {
	return []namedRead{
		{name: "Read", run: func() error {
			_, _, err := store.Read(connection, 0)
			return err
		}},
		{name: "HasCalls", run: func() error {
			_, err := store.HasCalls(connection)
			return err
		}},
		{name: "SkippedLines", run: func() error {
			_, err := store.SkippedLines(connection)
			return err
		}},
	}
}

func TestAppendDoesNotWaitForAPublicReadInProgress(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	appendAll(t, store, connection, entry{Seq: 1})

	for _, read := range publicReads(store, connection) {
		t.Run(read.name, func(t *testing.T) {
			held := holdRead(t, store, read.run)
			appendWhileReadHeld(t, store, entry{Seq: 2})
			if err := held.finish(t); err != nil {
				t.Fatalf("held %s: %v", read.name, err)
			}
		})
	}
}

func TestPublicReadsIgnoreRecordsAppendedAfterTheyStart(t *testing.T) {
	const connection = "provider:arbor"

	t.Run("Read", func(t *testing.T) {
		store, _ := openStore(t)
		appendAll(t, store, connection, entry{Seq: 1})
		var records []json.RawMessage
		held := holdRead(t, store, func() error {
			var err error
			records, _, err = store.Read(connection, 0)
			return err
		})
		appendWhileReadHeld(t, store, entry{Seq: 2})
		if err := held.finish(t); err != nil {
			t.Fatalf("held Read: %v", err)
		}
		if got := decodeSeqs(t, records); !slices.Equal(got, []int{1}) {
			t.Fatalf("Read returned %v, want the snapshot [1] taken before the append", got)
		}
	})

	t.Run("HasCalls", func(t *testing.T) {
		store, _ := openStore(t)
		appendRaw(t, store, connection, "not a record\n")
		var found bool
		held := holdRead(t, store, func() error {
			var err error
			found, err = store.HasCalls(connection)
			return err
		})
		appendWhileReadHeld(t, store, entry{Seq: 1})
		if err := held.finish(t); err != nil {
			t.Fatalf("held HasCalls: %v", err)
		}
		if found {
			t.Fatal("HasCalls = true for the snapshot taken before any record, want false")
		}
	})

	t.Run("SkippedLines", func(t *testing.T) {
		store, _ := openStore(t)
		appendAll(t, store, connection, entry{Seq: 1})
		var skipped int
		held := holdRead(t, store, func() error {
			var err error
			skipped, err = store.SkippedLines(connection)
			return err
		})
		appendRaw(t, store, connection, strings.Repeat("a", jsonl.MaxRecordLine+1)+"\n")
		if err := held.finish(t); err != nil {
			t.Fatalf("held SkippedLines: %v", err)
		}
		if skipped != 0 {
			t.Fatalf("SkippedLines = %d for the snapshot taken before the line, want 0", skipped)
		}
	})
}

func TestAppendDuringAHeldReadKeepsTheRecord(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	path := store.path(connection)
	appendAll(t, store, connection, entry{Seq: 1, Padding: strings.Repeat("x", 900<<10)})

	var snapshot []json.RawMessage
	held := holdRead(t, store, func() error {
		var err error
		snapshot, _, err = store.Read(connection, 0)
		return err
	})
	result := appendWhileReadHeld(t, store, entry{Seq: 2, Padding: strings.Repeat("x", 300<<10)})
	if err := held.finish(t); err != nil {
		t.Fatalf("held Read: %v", err)
	}
	if got := decodeSeqs(t, snapshot); !slices.Equal(got, []int{1}) {
		t.Fatalf("held Read returned %v, want the snapshot [1]", got)
	}

	_, statErr := os.Stat(jsonl.Generation(path, 1))
	rotated := statErr == nil
	if runtime.GOOS == "windows" {
		if rotated || result.RotationDeferred == nil {
			t.Fatalf("Append under a held read rotated %v with deferred %v, want no rotation and the deferral reported", rotated, result.RotationDeferred)
		}
	} else if !rotated || result.RotationDeferred != nil {
		t.Fatalf("Append under a held read rotated %v with deferred %v, want the rename to succeed with nothing deferred", rotated, result.RotationDeferred)
	}

	records, _, err := store.Read(connection, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("Read returned %v after the held read ended, want [1 2]", got)
	}

	appendAll(t, store, connection, entry{Seq: 3})
	records, _, err = store.Read(connection, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("Read returned %v after the next append, want [1 2 3]", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > maxJournal {
		t.Fatalf("current journal holds %d bytes after the next append, want the rotation retried to bring it under %d", info.Size(), maxJournal)
	}
}

func TestReadDuringRotationKeepsTheSnapshotTakenBeforeIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows defers a rotation while a read holds the journal, see TestAppendDuringAHeldReadKeepsTheRecord")
	}
	store, _ := openStore(t)
	const connection = "provider:arbor"
	padding := strings.Repeat("x", 600<<10)
	appendAll(
		t, store, connection,
		entry{Seq: 1, Padding: padding},
		entry{Seq: 2, Padding: padding},
		entry{Seq: 3},
	)

	var snapshot []json.RawMessage
	held := holdRead(t, store, func() error {
		var err error
		snapshot, _, err = store.Read(connection, 0)
		return err
	})
	appendWhileReadHeld(t, store, entry{Seq: 4, Padding: padding})
	if err := held.finish(t); err != nil {
		t.Fatalf("held read: %v", err)
	}
	if got := decodeSeqs(t, snapshot); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("read %v across a rotation during the read, want the snapshot [1 2 3]", got)
	}

	records, _, err := store.Read(connection, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); !slices.Equal(got, []int{2, 3, 4}) {
		t.Fatalf("read %v after the rotation, want [2 3 4]", got)
	}
}

func blockRotation(t *testing.T, store *Store, connection string) string {
	t.Helper()
	blocker := jsonl.Generation(store.path(connection), 1)
	if err := os.Mkdir(blocker, dirMode); err != nil {
		t.Fatal(err)
	}
	return blocker
}

func TestAppendKeepsTheRecordWhenRotationFailsWithinTheBound(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	appendAll(t, store, connection, entry{Seq: 1, Padding: strings.Repeat("x", 900<<10)})
	blocker := blockRotation(t, store, connection)

	result, err := store.Append(connection, entry{Seq: 2, Padding: strings.Repeat("x", 300<<10)})
	if err != nil {
		t.Fatalf("Append = %v, want the record kept while the rotation is blocked", err)
	}
	if result.RotationDeferred == nil {
		t.Fatal("Append reported no deferred rotation while the rename was blocked")
	}
	if errors.Is(result.RotationDeferred, jsonl.ErrRotationBlocked) {
		t.Fatalf("deferred rotation %v is reported as blocked, want it kept within the bound", result.RotationDeferred)
	}
	if err = os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	appendAll(t, store, connection, entry{Seq: 3})

	records, _, err := store.Read(connection, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSeqs(t, records); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("read %v, want [1 2 3] once the rotation can run again", got)
	}
}

func TestAppendRefusesWhenRotationFailsPastTheBound(t *testing.T) {
	store, _ := openStore(t)
	const connection = "provider:arbor"
	path := store.path(connection)
	if err := os.WriteFile(path, bytes.Repeat([]byte("\n"), 2*maxJournal), fileMode); err != nil {
		t.Fatal(err)
	}
	blockRotation(t, store, connection)

	if _, err := store.Append(connection, entry{Seq: 2}); !errors.Is(err, jsonl.ErrRotationBlocked) {
		t.Fatalf("Append = %v, want ErrRotationBlocked", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 2*maxJournal {
		t.Fatalf("refused append left the journal at %d bytes, want it unchanged at %d", info.Size(), 2*maxJournal)
	}
}

func writeJournal(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), fileMode); err != nil {
		t.Fatal(err)
	}
}

func withoutGC(t *testing.T) {
	t.Helper()
	previous := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(previous) })
}

func openDescriptors(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestReadsReleaseEveryJournalFile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("counts open descriptors through /proc/self/fd")
	}
	store, _ := openStore(t)
	const connection = "provider:arbor"
	path := store.path(connection)
	writeJournal(t, jsonl.Generation(path, 1), `{"seq":1}`+"\n")
	writeJournal(t, path, `{"seq":2}`+"\n")
	withoutGC(t)

	reads := publicReads(store, connection)
	for _, read := range reads {
		if err := read.run(); err != nil {
			t.Fatalf("%s: %v", read.name, err)
		}
	}
	before := openDescriptors(t)
	for range 50 {
		for _, read := range reads {
			if err := read.run(); err != nil {
				t.Fatalf("%s: %v", read.name, err)
			}
		}
	}
	if after := openDescriptors(t); after > before {
		t.Fatalf("reads left %d descriptors open over 50 rounds, want none", after-before)
	}
}

func TestReadsReleaseTheRotatedJournalWhenTheCurrentOneFailsToOpen(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a symbolic link loop, which only Linux opens with ELOOP")
	}
	store, _ := openStore(t)
	const connection = "provider:arbor"
	path := store.path(connection)
	writeJournal(t, jsonl.Generation(path, 1), `{"seq":1}`+"\n")
	if err := os.Symlink(path, path); err != nil {
		t.Fatal(err)
	}
	withoutGC(t)

	reads := publicReads(store, connection)
	for _, read := range reads {
		if err := read.run(); err == nil {
			t.Fatalf("%s returned no error for a journal that cannot be opened", read.name)
		}
	}
	before := openDescriptors(t)
	for range 50 {
		for _, read := range reads {
			if err := read.run(); err == nil {
				t.Fatalf("%s returned no error for a journal that cannot be opened", read.name)
			}
		}
	}
	if after := openDescriptors(t); after > before {
		t.Fatalf("failed reads left %d descriptors open over 50 rounds, want none", after-before)
	}
}
