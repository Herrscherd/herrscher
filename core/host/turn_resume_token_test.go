package host

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
)

func tokensKeptAfter(t *testing.T, reply contracts.Event) []string {
	t.Helper()
	agent := newStandInAgent()
	var kept []string
	marks := oneshot.Marks{Resume: func(token string) { kept = append(kept, token) }}
	driver := testDriver(driverNeeds{name: "s", link: agent.link(), sink: sessionSink{Marks: marks}})
	agent.answers(t, driver, inputFrame("hello"), reply)
	return kept
}

func TestATurnKeepsTheResumeTokenOfItsReply(t *testing.T) {
	kept := tokensKeptAfter(t, contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true, Resume: "sid-1"})
	if !slices.Equal(kept, []string{"sid-1"}) {
		t.Fatalf("kept tokens = %q, want the one of the reply", kept)
	}
}

func TestAnInterruptedTurnKeepsTheResumeTokenOfItsReply(t *testing.T) {
	kept := tokensKeptAfter(t, contracts.Event{T: eventwire.EventReply, Done: true, Outcome: contracts.TurnInterrupted, Resume: "sid-1"})
	if !slices.Equal(kept, []string{"sid-1"}) {
		t.Fatalf("kept tokens = %q, want the one of the interrupted reply", kept)
	}
}

func TestAReplyWithoutAResumeTokenLeavesTheOneKept(t *testing.T) {
	if kept := tokensKeptAfter(t, contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}); len(kept) != 0 {
		t.Fatalf("kept tokens = %q, want none", kept)
	}
}
