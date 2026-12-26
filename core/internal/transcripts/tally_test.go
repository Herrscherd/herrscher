package transcripts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestTallyFoldsAppendedEntriesIncrementally(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"2026-01-01T10:00:00Z","role":"user","text":"salut"}`+"\n"+
		`{"ts":"2026-01-01T10:00:05Z","role":"assistant","text":"bonjour","cost":0.25}`+"\n")
	cache := NewCache(quietLog())

	if got := cache.Tally(path); got.Cost != 0.25 || got.LastTs != "2026-01-01T10:00:05Z" || got.LastText != "bonjour" || got.LastUser != "salut" {
		t.Fatalf("first tally = %+v", got)
	}
	appendFile(t, path, `{"ts":"2026-01-01T10:01:00Z","role":"assistant","text":"fini","cost":0.5}`+"\n")
	if got := cache.Tally(path); got.Cost != 0.75 || got.LastDone != "2026-01-01T10:01:00Z" || got.LastText != "fini" {
		t.Fatalf("second tally = %+v", got)
	}
}

func TestTallyMatchesAFreshFoldAfterCompaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"one","cost":1}`+"\n"+
		`{"ts":"t2","role":"assistant","text":"two","cost":2}`+"\n"+
		`{"ts":"t3","role":"assistant","text":"three","cost":4}`+"\n")
	cache := NewCache(quietLog())
	cache.Tally(path)

	if err := atomicfile.Write(path, []byte(`{"ts":"t9","role":"assistant","text":"kept","cost":8}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	appendFile(t, path, `{"ts":"t10","role":"user","text":"grown past the old offset","cost":16}`+"\n"+
		`{"ts":"t11","role":"assistant","text":"more","cost":32}`+"\n")

	if got, want := cache.Tally(path), NewCache(quietLog()).Tally(path); got != want {
		t.Fatalf("tally after compaction = %+v, fresh fold = %+v", got, want)
	}
}

func TestTallyCountsAnUnterminatedEntryOnceAndNotTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"a","cost":1}`)
	cache := NewCache(quietLog())
	if got := cache.Tally(path); got.Entries != 1 || got.Cost != 1 {
		t.Fatalf("unterminated entry tally = %+v, want it counted", got)
	}
	appendFile(t, path, "\n")
	if got := cache.Tally(path); got.Entries != 1 || got.Cost != 1 {
		t.Fatalf("entry counted twice once terminated: %+v", got)
	}
	appendFile(t, path, `{"ts":"t2","role":"assistant","text":"b","cost":2}`+"\n")
	if got := cache.Tally(path); got.Entries != 2 || got.Cost != 3 {
		t.Fatalf("following entry tally = %+v", got)
	}
}

func TestTallyKeepsTheAssistantUsageApartFromEverySpend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"user","text":"q","cost":2}`+"\n"+
		`{"ts":"t2","role":"assistant","text":"a","cost":3,"tokens_in":10,"tokens_out":5}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if got.Cost != 5 || got.Assistant.Cost != 3 || got.Assistant.Turns != 1 || got.Assistant.TokensIn != 10 || got.Assistant.TokensOut != 5 {
		t.Fatalf("tally = %+v, want all spend 5 and assistant spend 3", got)
	}
}

func TestTallyOfAMissingTranscriptIsEmptyAndForgetsARemovedOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"a","cost":1}`+"\n")
	cache := NewCache(quietLog())
	cache.Tally(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := cache.Tally(path); got != (Tally{}) {
		t.Fatalf("removed transcript still folded: %+v", got)
	}
	writeFile(t, path, `{"ts":"t5","role":"user","text":"new life"}`+"\n")
	if got := cache.Tally(path); got.Entries != 1 || got.LastUser != "new life" {
		t.Fatalf("recreated transcript tally = %+v", got)
	}
}

func TestTallyClipsTheLastTextsReplyAndUserToTextMax(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	long := strings.Repeat("é", textMax+60)
	writeFile(t, path, `{"ts":"t1","role":"user","text":"`+long+`"}`+"\n"+
		`{"ts":"t2","role":"assistant","text":"`+long+`","cost":1}`+"\n")
	cache := NewCache(quietLog())
	got := cache.Tally(path)
	want := strings.Repeat("é", textMax)
	if got.LastUser != want || got.LastText != want || got.LastReply != want {
		t.Fatalf("LastUser has %d runes, LastText %d, LastReply %d, want %d each", len([]rune(got.LastUser)), len([]rune(got.LastText)), len([]rune(got.LastReply)), textMax)
	}
}

func TestTallyReplyIsTheTextTheUserSaw(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"brut","displayed":"affiché","cost":1}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if got.LastReply != "affiché" || got.LastText != "brut" {
		t.Fatalf("LastReply = %q, LastText = %q; want the displayed text for the reply", got.LastReply, got.LastText)
	}
}

func TestTallyDropsTheEntryOfATranscriptThatIsGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"a","cost":1}`+"\n")
	cache := NewCache(quietLog())
	cache.Tally(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	cache.Tally(path)
	if n := len(cache.files); n != 0 {
		t.Fatalf("cache still holds %d folds for a transcript that is gone", n)
	}
}

func TestForgetDropsTheFoldAndTheSummaryOfATranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"assistant","text":"a","cost":1}`+"\n")
	cache := NewCache(quietLog())
	cache.Tally(path)
	cache.Summary(path)
	cache.Forget(path)
	if n := len(cache.files) + len(cache.summaries); n != 0 {
		t.Fatalf("cache still holds %d entries after Forget", n)
	}
}

func tallyLine(ts, text, cost string) string {
	return `{"ts":"` + ts + `","role":"assistant","text":"` + text + `","cost":` + cost + "}\n"
}

func TestTallyRereadsAFileRewrittenInPlaceThenAppended(t *testing.T) {
	rewrites := map[string]string{
		"same size": tallyLine("t1", "cccc", "2") + tallyLine("t2", "dddd", "2"),
		"larger":    tallyLine("t1", "cccc", "2") + tallyLine("t2", "dddd", "2") + tallyLine("t3", "eeee", "2"),
	}
	for name, rewrite := range rewrites {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			writeFile(t, path, tallyLine("t1", "aaaa", "1")+tallyLine("t2", "bbbb", "1"))
			cache := NewCache(quietLog())
			cache.Tally(path)

			writeFile(t, path, rewrite)
			appendFile(t, path, tallyLine("t9", "ffff", "1"))

			got := cache.Tally(path)
			if want := NewCache(quietLog()).Tally(path); got != want {
				t.Fatalf("incremental fold after an in-place rewrite = %+v, fresh fold = %+v", got, want)
			}
		})
	}
}

func TestTallyReplyDateIsTheDateOfTheLastShownReply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"2026-12-26T10:00:00Z","role":"assistant","text":"premier"}`+"\n"+`{"ts":"2026-12-26T11:00:00Z","role":"assistant","text":"","cost":1}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if got.LastReplyAt != "2026-12-26T10:00:00Z" {
		t.Fatalf("LastReplyAt = %q, want the date of the last entry that shows a reply", got.LastReplyAt)
	}
}

func TestTallyReplyDateIsAbsentWhenTheLastReplyIsUndated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"2026-12-26T10:00:00Z","role":"assistant","text":"premier"}`+"\n"+`{"role":"assistant","text":"second"}`+"\n")
	got := NewCache(quietLog()).Tally(path)
	if got.LastReplyAt != "" {
		t.Fatalf("LastReplyAt = %q, want none: the last reply has no date, the first one must not be attached to it", got.LastReplyAt)
	}
	if got.LastReply != "second" {
		t.Fatalf("LastReply = %q, want the undated reply", got.LastReply)
	}
}
