package turn

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

func TestTurnOfOverwritesMentionsASenderInjected(t *testing.T) {
	host := []contracts.TurnMention{{Repo: "o/r", Number: 1, Kind: contracts.MentionIssue, State: contracts.MentionOpen, Title: "vrai"}}
	e := &Engine{needs: Needs{Mentions: func(context.Context, gateway.Inbound) []contracts.TurnMention { return host }}}
	inbound := gateway.Inbound{Context: &contracts.TurnContext{Mentions: []contracts.TurnMention{{Title: "faux"}}}}
	turn := e.turnOf(context.Background(), inbound, exchange.Exchange{})
	if turn == nil || len(turn.Mentions) != 1 || turn.Mentions[0].Title != "vrai" {
		t.Fatalf("turn mentions = %+v, want only the host reading", turn)
	}
	if inbound.Context.Mentions[0].Title != "faux" {
		t.Fatal("the gateway turn context was modified in place")
	}
}

func TestTurnOfWithoutContextAndMentionsStaysNil(t *testing.T) {
	e := &Engine{needs: Needs{Mentions: func(context.Context, gateway.Inbound) []contracts.TurnMention { return nil }}}
	if turn := e.turnOf(context.Background(), gateway.Inbound{}, exchange.Exchange{}); turn != nil {
		t.Fatalf("turn = %+v, want nil for a message with no context and no mention", turn)
	}
}

func TestTurnOfNeverReadsMentionsOfAnotherSession(t *testing.T) {
	called := false
	e := &Engine{needs: Needs{Mentions: func(context.Context, gateway.Inbound) []contracts.TurnMention {
		called = true
		return nil
	}}}
	e.mentionsOf(context.Background(), gateway.Inbound{}, exchange.Exchange{From: "autre"})
	if called {
		t.Fatal("a message from another session read the forge")
	}
}
