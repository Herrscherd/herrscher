package record

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"slices"
	"testing"
	"time"
)

func TestAPersonIsNotedOnce(t *testing.T) {
	fx := newFixture()
	for _, person := range []string{"leo", "", "ana", "leo"} {
		fx.Heard(person)
	}
	if want := []string{"leo", "ana"}; !slices.Equal(fx.people, want) {
		t.Fatalf("people = %q, want %q", fx.people, want)
	}
}

func TestARecordThatKeepsNothingStillCountsTheTurn(t *testing.T) {
	book := New(Needs{Now: time.Now})
	book.Heard("leo")
	turn := book.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour"})
	turn.Begin()
	event := reply("salut")
	eventview.Of(event).TokensIn, eventview.Of(event).Cost = 12, 0.5
	event = turn.End(t.Context(), event)
	turn.Reply(t.Context(), event, eventview.Of(event).Text)
	turn.Abandon(t.Context())
	if eventview.Of(event).Cost != 0.5 || turn.Context() != 12 {
		t.Fatalf("cost = %v, context = %d; want the cost of the event and 12", eventview.Of(event).Cost, turn.Context())
	}
}

func TestAnInterruptionIsALineOfTheHost(t *testing.T) {
	at := time.Date(2026, time.December, 26, 9, 0, 0, 0, time.UTC)
	line := Interruption("t1", at)
	if line.Speaker != Host || !line.Interrupted || line.TurnID != "t1" || !line.At.Equal(at) {
		t.Fatalf("line = %+v", line)
	}
}
