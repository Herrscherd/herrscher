package record

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCompletedTurnIsMarkedWithItsSource(t *testing.T) {
	fx := newFixture()
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour"})
	fx.finish(t.Context(), turn, reply("salut"))

	if !slices.Equal(fx.completed, []string{"t1 false"}) {
		t.Fatalf("completed = %q, want the turn of this session", fx.completed)
	}
}

func TestTurnStartedByAnotherSessionIsMarkedAsSuch(t *testing.T) {
	fx := newFixture()
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour", FromSession: true})
	fx.finish(t.Context(), turn, reply("salut"))

	if !slices.Equal(fx.completed, []string{"t1 true"}) {
		t.Fatalf("completed = %q, want the turn marked as started by another session", fx.completed)
	}
}

func TestFailedTurnIsNotCompleted(t *testing.T) {
	fx := newFixture()
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour"})
	fx.finish(t.Context(), turn, contracts.ReplyEvent{Outcome: contracts.TurnFailed})

	if len(fx.completed) != 0 {
		t.Fatalf("completed = %q, want none for a failed turn", fx.completed)
	}
}

func TestInterruptedTurnIsNotCompleted(t *testing.T) {
	fx := newFixture()
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour"})
	fx.finish(t.Context(), turn, contracts.ReplyEvent{Outcome: contracts.TurnInterrupted})

	if len(fx.completed) != 0 {
		t.Fatalf("completed = %q, want none for an interrupted turn", fx.completed)
	}
}
