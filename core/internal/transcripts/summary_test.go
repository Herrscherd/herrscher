package transcripts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSummarizeFindsOlderContextBeyondTheTailWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	filler := strings.Repeat("z", 40<<10)
	var body strings.Builder
	body.WriteString(`{"ts":"2026-01-01T10:00:00Z","role":"assistant","text":"old","ctx_tokens":900}` + "\n")
	for range 4 {
		body.WriteString(`{"role":"user","text":"` + filler + `"}` + "\n")
	}
	body.WriteString(`{"ts":"2026-01-01T11:00:00Z","role":"user","text":"newest"}` + "\n")
	writeFile(t, path, body.String())

	sum := Summarize(quietLog(), path)
	if sum.LastTs != "2026-01-01T11:00:00Z" || sum.ContextTokens != 900 {
		t.Fatalf("Summarize = %+v, want last ts of the newest entry and the context of the older turn", sum)
	}
}

func TestSummarizeDoesNotScanPastItsByteBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	const fileBytes = 4<<20 + 1<<10
	old := `{"ts":"2026-01-01T10:00:00Z","role":"assistant","text":"ancien contexte","ctx_tokens":900}` + "\n"
	closing := `{"ts":"2026-01-01T11:00:00Z","role":"user","text":"newest"}` + "\n"
	const padPrefix = `{"role":"user","text":"`
	const padSuffix = `"}` + "\n"
	filler := `{"role":"user","text":"` + strings.Repeat("z", 64<<10) + `"}` + "\n"
	var body strings.Builder
	body.WriteString(old)
	for body.Len()+len(filler)+len(closing) <= fileBytes-len(padPrefix)-len(padSuffix)-1 {
		body.WriteString(filler)
	}
	padding := fileBytes - body.Len() - len(closing) - len(padPrefix) - len(padSuffix)
	body.WriteString(padPrefix + strings.Repeat("z", padding) + padSuffix)
	body.WriteString(closing)
	writeFile(t, path, body.String())

	sum := Summarize(quietLog(), path)
	if sum.LastTs != "2026-01-01T11:00:00Z" || sum.ContextTokens != 0 {
		t.Fatalf("Summarize = %+v, want the last ts and no context beyond the %d-byte budget", sum, summaryScanBytes)
	}
}

func TestSummaryCacheReusesTheSummaryUntilTheFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"2026-01-01T10:00:00Z","role":"user","text":"a"}`+"\n")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache := NewCache(quietLog())
	if got := cache.Summary(path).LastTs; got != "2026-01-01T10:00:00Z" {
		t.Fatalf("first summary = %q", got)
	}

	writeFile(t, path, `{"ts":"2026-01-01T10:00:01Z","role":"user","text":"a"}`+"\n")
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := cache.Summary(path).LastTs; got != "2026-01-01T10:00:00Z" {
		t.Fatalf("unchanged size and mtime re-read the file: %q", got)
	}

	writeFile(t, path, `{"ts":"2026-01-01T10:00:02Z","role":"user","text":"a"}`+"\n")
	moved := before.ModTime().Add(time.Second)
	if err := os.Chtimes(path, moved, moved); err != nil {
		t.Fatal(err)
	}
	if got := cache.Summary(path).LastTs; got != "2026-01-01T10:00:02Z" {
		t.Fatalf("same size with a new mtime not re-read: %q", got)
	}

	appendFile(t, path, `{"ts":"2026-01-01T10:00:09Z","role":"user","text":"b"}`+"\n")
	if err := os.Chtimes(path, moved, moved); err != nil {
		t.Fatal(err)
	}
	if got := cache.Summary(path).LastTs; got != "2026-01-01T10:00:09Z" {
		t.Fatalf("grown file with the old mtime not re-read: %q", got)
	}
}

func appendFile(t *testing.T, path, body string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(body); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
