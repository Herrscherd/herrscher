package eventjournal

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const journalBase = 1000

func journalFromBase() *Journal {
	return New(time.UnixMicro(journalBase))
}

func catchUpNow(journal *Journal, cursor protocol.EventCursor) []contracts.EventFrame {
	return journal.CatchUp(cursor, journal.Current())
}

func TestJournalSeqStartsAboveEveryEarlierDaemon(t *testing.T) {
	before := uint64(time.Now().UnixMicro())
	journal := New(time.Now())
	if first := journal.Record("a", contracts.Event{Body: contracts.HumanEvent{}}); first.Seq <= before {
		t.Fatalf("first seq %d must be above the clock at start %d", first.Seq, before)
	}
}

func TestJournalCatchUpReturnsWhatFollowed(t *testing.T) {
	journal := journalFromBase()
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	seen := journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "Read x"}})
	journal.Record("b", contracts.Event{Body: contracts.StatusTextEvent{Text: "other"}})
	journal.Record("a", contracts.Event{Body: contracts.ReplyEvent{Text: "r"}})
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(seen.Seq)}); !framestest.Same(got, "reply:r", "caught_up:idle") {
		t.Fatalf("since %d = %v", seen.Seq, framestest.Texts(got))
	}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))}); len(got) != 4 {
		t.Fatalf("since the daemon start = %v, want the whole ring", framestest.Texts(got))
	}
}

func TestJournalCatchUpFromAnEarlierDaemonReportsAGap(t *testing.T) {
	journal := journalFromBase()
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	want := []string{"gap:expired", "human:q", "caught_up:running"}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(uint64(journalBase - 1))}); !framestest.Same(got, want...) {
		t.Fatalf("a seq from before a restart = %v, want %v", framestest.Texts(got), want)
	}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(uint64(journalBase * 2))}); !framestest.Same(got, want...) {
		t.Fatalf("a seq ahead of the daemon = %v, want %v", framestest.Texts(got), want)
	}
}

func TestJournalCatchUpPastATrimmedRingReportsAGap(t *testing.T) {
	journal := journalFromBase()
	first := journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "0"}})
	for idx := range ringDepth {
		journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: strconv.Itoa(idx + 1)}})
	}
	got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(first.Seq - 1)})
	if got[0].Body.Type() != contracts.EventGap || framestest.Texts(got[1:2])[0] != "status:1" {
		t.Fatalf("a seq trimmed out of the ring = %v", framestest.Texts(got[:2]))
	}
	got = catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(first.Seq)})
	if got[0].Body.Type() == contracts.EventGap {
		t.Fatal("the last trimmed seq leaves nothing missing")
	}
}

func TestJournalMergesChunksWithoutRepeatingSeenText(t *testing.T) {
	journal := journalFromBase()
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "hel"}})
	seen := journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "lo "}})
	upTo := journal.Current()
	last := journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "world"}})
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a"}); !framestest.Same(got, "human:q", "chunk:hello world", "caught_up:running") || got[1].Seq != last.Seq {
		t.Fatalf("current turn = %v", framestest.Texts(got))
	}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(seen.Seq)}); !framestest.Same(got, "chunk:world", "caught_up:running") {
		t.Fatalf("since the middle of a merged chunk = %v", framestest.Texts(got))
	}
	if got := journal.CatchUp(protocol.EventCursor{Session: "a"}, upTo); !framestest.Same(got, "human:q", "chunk:hello ", "caught_up:running") || got[1].Seq != seen.Seq {
		t.Fatalf("a catch-up bounded before the last chunk = %v", framestest.Texts(got))
	}
}

func TestJournalCurrentTurnAndItsState(t *testing.T) {
	journal := journalFromBase()
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "old"}})
	journal.Record("a", contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a"}); !framestest.Same(got, "human:old", "reply:done", "caught_up:idle") {
		t.Fatalf("a finished turn = %v", framestest.Texts(got))
	}
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "new"}})
	journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "Bash ls"}})
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a"}); !framestest.Same(got, "human:new", "status:Bash ls", "caught_up:running") {
		t.Fatalf("current turn = %v", framestest.Texts(got))
	}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "none"}); !framestest.Same(got, "caught_up:empty") {
		t.Fatalf("unknown session = %v", framestest.Texts(got))
	}
}

func TestJournalIsBoundedInEventsAndBytes(t *testing.T) {
	journal := journalFromBase()
	for idx := range ringDepth + 10 {
		journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: strconv.Itoa(idx)}})
	}
	held := journal.rings["a"].entries
	first, ok := held[0].Body.(contracts.StatusTextEvent)
	if !ok || len(held) != ringDepth || first.Text != "10" {
		t.Fatalf("ring holds %d events from %q, want %d from \"10\"", len(held), first.Text, ringDepth)
	}
	big := strings.Repeat("x", chunkBytes)
	for range ringBytes/chunkBytes + 4 {
		journal.Record("big", contracts.Event{Body: contracts.ChunkEvent{Text: big}})
	}
	if ring := journal.rings["big"]; ring.bytes > ringBytes || len(ring.entries) < 2 {
		t.Fatalf("ring holds %d bytes in %d entries, cap %d", ring.bytes, len(ring.entries), ringBytes)
	}
	for range chunkMarks + 1 {
		journal.Record("marks", contracts.Event{Body: contracts.ChunkEvent{}})
	}
	if entries := journal.rings["marks"].entries; len(entries) != 2 || len(entries[0].marks) != chunkMarks {
		t.Fatalf("a merged chunk must stop at %d marks, got %d entries", chunkMarks, len(entries))
	}
}

func TestJournalEvictsTheQuietestSessionAndRemembersIt(t *testing.T) {
	journal := journalFromBase()
	seen := journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{}})
	for idx := range maxSessions {
		journal.Record("s"+strconv.Itoa(idx), contracts.Event{Body: contracts.StatusTextEvent{}})
	}
	if len(journal.rings) != maxSessions {
		t.Fatalf("journal holds %d sessions, want %d", len(journal.rings), maxSessions)
	}
	if _, kept := journal.rings["a"]; kept {
		t.Fatal("the quietest session must be evicted first")
	}
	if got := catchUpNow(journal, protocol.EventCursor{Session: "a", Since: new(seen.Seq - 1)}); !framestest.Same(got, "gap:expired", "caught_up:empty") {
		t.Fatalf("an evicted session = %v", framestest.Texts(got))
	}
}

func TestJournalRenameMovesTheRing(t *testing.T) {
	journal := journalFromBase()
	journal.Record("old", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	journal.Rename("old", "new")
	got := catchUpNow(journal, protocol.EventCursor{Session: "new"})
	if !framestest.Same(got, "human:q", "caught_up:running") || got[0].Session != "new" {
		t.Fatalf("renamed ring = %+v", got)
	}
	if _, kept := journal.rings["old"]; kept {
		t.Fatal("the old name must keep no ring")
	}
}

func TestJournalOwesAgreesWithWhatCatchUpReplays(t *testing.T) {
	journal := journalFromBase()
	journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "s"}})
	journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "hel"}})
	journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "lo"}})
	cursors := []protocol.EventCursor{
		{Session: "a"},
		{Session: "a", Since: new(uint64(journalBase))},
		{Session: "a", Since: new(uint64(journalBase + 1))},
		{Session: "a", Since: new(uint64(journalBase + 2))},
		{Session: "a", Since: new(uint64(journalBase + 3))},
		{Session: "a", Since: new(uint64(journalBase + 4))},
		{Session: "a", Since: new(uint64(journalBase + 9))},
		{Session: "b"},
		{Session: "b", Since: new(uint64(journalBase + 1))},
	}
	for upTo := uint64(journalBase); upTo <= journal.Current(); upTo++ {
		for _, cursor := range cursors {
			replays := false
			for _, frame := range journal.CatchUp(cursor, upTo) {
				replays = replays || frame.Body.Type() != contracts.EventCaughtUp
			}
			if got := journal.Owes(cursor, upTo); got != replays {
				t.Fatalf("owes(%+v, %d) = %v, catchUp replays something = %v", cursor, upTo, got, replays)
			}
		}
	}
}

func TestJournalCostCountsEveryToolCallField(t *testing.T) {
	bare := ringEntry{EventFrame: contracts.EventFrame{Event: contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{}}}}}
	filled := ringEntry{EventFrame: contracts.EventFrame{Event: contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "id", Tool: "tool", Detail: "detail", Command: "command", Error: "error"}}}}}
	want := len("id") + len("tool") + len("detail") + len("command") + len("error")
	if got := filled.cost() - bare.cost(); got != want {
		t.Fatalf("the tool call's text adds %d to the cost, want %d", got, want)
	}
}

func TestJournalStoresToolDetailAndErrorWithinTheBound(t *testing.T) {
	journal := journalFromBase()
	huge := strings.Repeat("e", 1<<20)
	for range ringDepth {
		journal.Record("tools", contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "c", Tool: "bash", Detail: huge, Error: huge, State: contracts.ToolCallFailed}}})
	}
	ring := journal.rings["tools"]
	if ring.bytes > ringBytes {
		t.Fatalf("ring holds %d bytes, cap %d: the tool fields are not counted", ring.bytes, ringBytes)
	}
	var counted, held int
	for idx := range ring.entries {
		counted += ring.entries[idx].cost()
		if call, carries := timeline.ToolCallOf(ring.entries[idx].Body); carries {
			held += len(call.Detail) + len(call.Error)
		}
	}
	if counted != ring.bytes {
		t.Fatalf("ring accounts %d bytes, its entries cost %d", ring.bytes, counted)
	}
	if held > ringBytes {
		t.Fatalf("ring keeps %d bytes of tool detail and error, cap %d", held, ringBytes)
	}
	last, _ := timeline.ToolCallOf(ring.entries[len(ring.entries)-1].Body)
	if len(last.Error) != timeline.MaxFieldBytes || len(last.Detail) != timeline.MaxFieldBytes {
		t.Fatalf("stored detail %d and error %d bytes, want both cut to %d", len(last.Detail), len(last.Error), timeline.MaxFieldBytes)
	}
}

func TestJournalStoresToolCommandCutToItsBound(t *testing.T) {
	journal := journalFromBase()
	huge := strings.Repeat("é", timeline.MaxCommandBytes)
	journal.Record("tools", contracts.Event{Body: contracts.StatusToolEvent{ToolCall: contracts.ToolCall{ID: "c", Tool: "bash", Command: huge, State: contracts.ToolCallStarted}}})
	last, _ := timeline.ToolCallOf(journal.rings["tools"].entries[0].Body)
	if len(last.Command) > timeline.MaxCommandBytes || !utf8.ValidString(last.Command) {
		t.Fatalf("stored command %d bytes, want at most %d and valid UTF-8", len(last.Command), timeline.MaxCommandBytes)
	}
}

func recordToolErrorOfAMebibyte(journal *Journal) {
	huge := strings.Repeat("e", 1<<20)
	journal.Record("tools", contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "c", Tool: "bash", Error: huge, State: contracts.ToolCallFailed}}})
}

func TestJournalReleasesTheToolTextItCuts(t *testing.T) {
	journal := journalFromBase()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 128 {
		recordToolErrorOfAMebibyte(journal)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	const margin = 32 << 20
	if retained := int64(after.HeapAlloc) - int64(before.HeapAlloc); retained > margin {
		t.Fatalf("the journal still holds %d bytes after GC for 128 errors of 1 MiB, want under %d: the cut keeps the whole error alive", retained, margin)
	}
	runtime.KeepAlive(journal)
}
