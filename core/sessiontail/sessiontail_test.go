package sessiontail

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestParseLinesAcceptsTheRangeAndDefaultsWhenEmpty(t *testing.T) {
	cases := map[string]int{"": DefaultLines, "1": 1, "42": 42, "500": MaxLines}
	for raw, want := range cases {
		got, err := ParseLines(raw)
		if err != nil || got != want {
			t.Fatalf("ParseLines(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
}

func TestParseLinesRefusesWhatIsNotAWholeNumberInRange(t *testing.T) {
	for _, raw := range []string{"0", "-1", "501", "2.5", "beaucoup"} {
		if _, err := ParseLines(raw); !errors.Is(err, ErrLines) {
			t.Fatalf("ParseLines(%q) error = %v; want ErrLines", raw, err)
		}
	}
}

func TestFromTranscriptMapsUserAndAssistantAndDropsTheRest(t *testing.T) {
	entries := []state.TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "salut"},
		{Ts: "t2", Role: "assistant", Text: "bonjour"},
		{Ts: "t3", Role: "system", Text: "ignoré"},
	}

	got := FromTranscript("revue", entries)
	if len(got) != 2 {
		t.Fatalf("want 2 lines, got %+v", got)
	}
	want := []Line{
		{Session: "revue", Kind: KindHuman, Ts: "t1", Text: "salut"},
		{Session: "revue", Kind: KindDone, Ts: "t2", Text: "bonjour"},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %+v; want %+v", i, got[i], want[i])
		}
	}
}

func TestFromTranscriptOfNothingIsEmpty(t *testing.T) {
	if got := FromTranscript("revue", nil); len(got) != 0 {
		t.Fatalf("want no line, got %+v", got)
	}
}

func TestFromEventKeepsTheEventsAFollowerReads(t *testing.T) {
	when := time.Date(2026, 12, 1, 10, 0, 5, 0, time.FixedZone("CET", 3600))
	cases := []struct {
		name  string
		event contracts.Event
		want  Kind
	}{
		{"human", contracts.Event{T: "human", Text: "x"}, KindHuman},
		{"chunk", contracts.Event{T: "chunk", Text: "x"}, KindText},
		{"status", contracts.Event{T: "status", Text: "x"}, KindStatus},
		{"paused", contracts.Event{T: "paused"}, KindPaused},
		{"abandoned", contracts.Event{T: "abandoned"}, KindAbandoned},
		{"end of turn", contracts.Event{T: "reply", Done: true}, KindDone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line, ok := FromEvent("revue", tc.event, when)
			if !ok || line.Kind != tc.want {
				t.Fatalf("FromEvent = %+v, %v; want kind %s", line, ok, tc.want)
			}
			if line.Session != "revue" || line.Ts != "2026-12-01T09:00:05Z" || line.Text != tc.event.Text {
				t.Fatalf("line not stamped in UTC with its session: %+v", line)
			}
		})
	}
}

func TestFromEventDropsBookkeepingAndPartialReplies(t *testing.T) {
	for _, event := range []contracts.Event{
		{T: "thinking", Text: "..."},
		{T: "todos"},
		{T: "reset"},
		{T: "reply", Done: false, Text: "en cours"},
	} {
		if line, ok := FromEvent("revue", event, time.Now()); ok {
			t.Fatalf("event %q must not reach the tail, got %+v", event.T, line)
		}
	}
}
