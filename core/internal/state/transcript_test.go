package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscriptEntryPersistsUsage(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "s1")
	if err := AppendTranscript(quietLog(), p, TranscriptEntry{Ts: "2026-07-26T00:00:00Z", Role: "assistant", Text: "ok", Cost: 0.004, TokensIn: 30, TokensOut: 55, CacheRead: 12, CacheCreate: 3, DurMs: 4200}); err != nil {
		t.Fatal(err)
	}
	got := ReadTranscript(quietLog(), p, -1)
	if len(got) != 1 || got[0].TokensOut != 55 || got[0].CacheRead != 12 || got[0].DurMs != 4200 {
		t.Fatalf("usage not persisted: %+v", got)
	}
}

func TestTranscriptAppendReadCap(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "sess")
	for i, role := range []string{"user", "assistant", "user", "assistant"} {
		if err := AppendTranscript(quietLog(), p, TranscriptEntry{Ts: "t", Role: role, Text: string(rune('a' + i))}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	all := ReadTranscript(quietLog(), p, 0)
	if len(all) != 4 {
		t.Fatalf("want 4 entries, got %d", len(all))
	}
	if all[0].Role != "user" || all[3].Role != "assistant" {
		t.Fatalf("order wrong: %+v", all)
	}
	last2 := ReadTranscript(quietLog(), p, 2)
	if len(last2) != 2 || last2[0].Text != "c" || last2[1].Text != "d" {
		t.Fatalf("cap wrong: %+v", last2)
	}
	if got := TranscriptPath(dir, "sess"); got != filepath.Join(dir, "transcripts", "sess.jsonl") {
		t.Fatalf("path: %s", got)
	}
}

func TestReadTranscriptHandlesHugeLine(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "sess")
	huge := strings.Repeat("z", 2<<20)
	for _, e := range []TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "hi"},
		{Ts: "t2", Role: "assistant", Text: huge},
	} {
		if err := AppendTranscript(quietLog(), p, e); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	all := ReadTranscript(quietLog(), p, 0)
	if len(all) != 2 {
		t.Fatalf("want 2 entries, got %d", len(all))
	}
	if len(all[1].Text) != len(huge) {
		t.Fatalf("huge entry truncated: want %d bytes, got %d", len(huge), len(all[1].Text))
	}
}

func TestTranscriptCompactionBoundsGrowth(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "sess")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("m", 5000)
	const n = 1000
	for i := range n {
		if err := AppendTranscript(quietLog(), p, TranscriptEntry{Ts: fmt.Sprintf("t%04d", i), Role: "user", Text: body}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if fi.Size() > transcriptMaxBytes {
		t.Fatalf("transcript not bounded: %d bytes > %d", fi.Size(), transcriptMaxBytes)
	}
	all := ReadTranscript(quietLog(), p, 0)
	if len(all) == 0 {
		t.Fatal("compaction dropped every entry")
	}
	if len(all) >= n {
		t.Fatalf("compaction retained all %d entries, expected fewer", len(all))
	}
	if last := all[len(all)-1]; last.Ts != fmt.Sprintf("t%04d", n-1) {
		t.Fatalf("newest entry lost: got %q", last.Ts)
	}
}

func TestTranscriptReadMissingAndRemove(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "gone")
	if got := ReadTranscript(quietLog(), p, 0); got != nil {
		t.Fatalf("missing file should read nil, got %v", got)
	}
	if err := RemoveTranscript(p); err != nil {
		t.Fatalf("remove missing should be nil, got %v", err)
	}
}

func TestTranscriptEntryPersistsOrigin(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "s1")
	if err := AppendTranscript(quietLog(), p, TranscriptEntry{Ts: "2026-07-26T00:00:00Z", Role: "user", Text: "salut", Origin: "passerelle"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendTranscript(quietLog(), p, TranscriptEntry{Ts: "2026-07-26T00:00:01Z", Role: "user", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	got := ReadTranscript(quietLog(), p, -1)
	if len(got) != 2 || got[0].Origin != "passerelle" || got[1].Origin != "" {
		t.Fatalf("origin not kept per entry: %+v", got)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"origin":"passerelle"`) || strings.Contains(lines[1], "origin") {
		t.Fatalf("origin must be written only when known: %q", raw)
	}
}

func TestReadTranscriptKeepsLegacyEntriesWithoutOrigin(t *testing.T) {
	dir := t.TempDir()
	p := TranscriptPath(dir, "s1")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"ts":"2026-07-26T00:00:00Z","role":"user","text":"ancien"}` + "\n"
	if err := os.WriteFile(p, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got := ReadTranscript(quietLog(), p, -1)
	if len(got) != 1 || got[0].Text != "ancien" || got[0].Ts != "2026-07-26T00:00:00Z" || got[0].Origin != "" {
		t.Fatalf("legacy entry not read as before: %+v", got)
	}
}
