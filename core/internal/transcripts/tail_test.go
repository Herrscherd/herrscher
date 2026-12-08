package transcripts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestLastMatchesFullReadForEveryLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	var body strings.Builder
	for idx := range 1500 {
		fmt.Fprintf(&body, `{"ts":"2026-01-01T10:%05d","role":"assistant","text":"%s"}`+"\n", idx, strings.Repeat("x", idx%37*90))
		if idx%211 == 0 {
			body.WriteString("not json at all\n\n")
		}
	}
	body.WriteString(`{"ts":"2026-01-02T00:00:00Z","role":"user","text":"last without newline"}`)
	writeFile(t, path, body.String())

	for _, limit := range []int{1, 3, 50, 200, 5000} {
		requireSameEntries(t, Last(quietLog(), path, limit), state.ReadTranscript(quietLog(), path, limit), limit)
	}
}

func TestLastKeepsAnEntryLargerThanTheFirstWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	huge := strings.Repeat("y", 300<<10)
	writeFile(t, path,
		`{"ts":"a","role":"user","text":"before"}`+"\n"+
			`{"ts":"b","role":"assistant","text":"`+huge+`"}`+"\n"+
			`{"ts":"c","role":"user","text":"after"}`+"\n")

	got := Last(quietLog(), path, 2)
	requireSameEntries(t, got, state.ReadTranscript(quietLog(), path, 2), 2)
	if len(got) != 2 || got[0].Ts != "b" || len(got[0].Text) != len(huge) {
		t.Fatalf("Last(quietLog(), 2) lost the oversized entry: %d entries", len(got))
	}
}

func TestLastOfMissingOrEmptyTranscriptIsNil(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.jsonl")
	writeFile(t, empty, "")
	for _, path := range []string{filepath.Join(dir, "absent.jsonl"), empty} {
		if got := Last(quietLog(), path, 200); got != nil {
			t.Fatalf("Last(quietLog(), %s) = %d entries, want nil", filepath.Base(path), len(got))
		}
	}
}

func requireSameEntries(t *testing.T, got, want []state.TranscriptEntry, limit int) {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("limit %d: tail read has %d entries, full read %d, or they differ", limit, len(got), len(want))
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
