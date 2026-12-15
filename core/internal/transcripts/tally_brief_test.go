package transcripts

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTallyKeepsTheFirstUserTextAsTheBrief(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"user","text":"consigne de départ"}`+"\n"+
		`{"ts":"t2","role":"assistant","text":"bien reçu"}`+"\n"+
		`{"ts":"t3","role":"user","text":"suite"}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if got.FirstUser != "consigne de départ" || got.LastUser != "suite" {
		t.Fatalf("brief = %q, last user = %q, want the first and the last user texts", got.FirstUser, got.LastUser)
	}
}

func TestTallyClipsTheBriefToTextMax(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	long := strings.Repeat("é", textMax+10)
	writeFile(t, path, `{"ts":"t1","role":"user","text":"`+long+`"}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if runes := []rune(got.FirstUser); len(runes) != textMax {
		t.Fatalf("brief has %d runes, want %d", len(runes), textMax)
	}
}

func TestTallyBriefStaysTheFirstUserTextAcrossAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"user","text":"premier"}`+"\n")
	cache := NewCache(quietLog())
	cache.Tally(path)
	appendFile(t, path, `{"ts":"t2","role":"user","text":"second"}`+"\n")
	if got := cache.Tally(path); got.FirstUser != "premier" {
		t.Fatalf("brief after append = %q, want premier", got.FirstUser)
	}
}
