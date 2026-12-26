package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAuthorIDIsOnlyTheGatewayAuthor(t *testing.T) {
	gateway := contracts.Inbound{AuthorID: "42"}
	if got := eventAuthorID(gateway, exchange{}); got != "42" {
		t.Fatalf("gateway author = %q, want 42", got)
	}
	if got := eventAuthorID(gateway, exchange{from: "lead"}); got != "" {
		t.Fatalf("author of a message sent by a session = %q, want none", got)
	}
	local := contracts.Inbound{AuthorID: authz.LocalPersonID}
	if got := eventAuthorID(local, exchange{}); got != "" {
		t.Fatalf("author of a local send = %q, want none", got)
	}
}

func TestHandoffCarriesTheSendingSession(t *testing.T) {
	if got := handoffEvent("task", handoffSender{exchange: exchange{from: "lead"}}).From; got != "lead" {
		t.Fatalf("handoff from = %q, want lead", got)
	}
	if got := handoffEvent("task", handoffSender{}).From; got != "" {
		t.Fatalf("handoff without a session from = %q, want none", got)
	}
}

func TestHandoffNamesItsSourceWhoeverCallsIt(t *testing.T) {
	callers := map[string]context.Context{
		"the operator":    WithLocalOperator(context.Background()),
		"another session": authz.WithPrincipal(context.Background(), authz.SessionPrincipal("gamma")),
	}
	for who, ctx := range callers {
		rec := &handoffRecord{}
		if _, err := runHandoff(ctx, fakeHandoff(rec, fixedClock(), "alpha"), map[string]string{paramName: "alpha", paramTo: "beta"}); err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		if rec.sentFrom != "alpha" {
			t.Fatalf("called by %s, the handoff is sent from %q, want alpha", who, rec.sentFrom)
		}
	}
}

func TestSeedNamesTheSessionThatRunsIt(t *testing.T) {
	fromSession := seedEvent("task", "turn", seedExchange(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))))
	if fromSession.From != "lead" {
		t.Fatalf("seed from a session carries from = %q, want lead", fromSession.From)
	}
	fromOperator := seedEvent("task", "turn", seedExchange(WithLocalOperator(context.Background())))
	if fromOperator.From != "" {
		t.Fatalf("seed from the operator carries from = %q, want none", fromOperator.From)
	}
}

func TestAQueuedMessageCarriesItsSenderAndNotItsGatewayAuthor(t *testing.T) {
	driver := testDriver(driverNeeds{name: "alpha"})
	inbound := contracts.Inbound{Author: "tester", AuthorID: "42", Text: "salut", Conversation: contracts.Conversation{Gateway: "chat"}}
	if err := driver.submitRead(t.Context(), inbound, exchange{from: "lead", genre: state.GenreMessage}, nil); err != nil {
		t.Fatal(err)
	}
	fromSession, ok := driver.queue.Take()
	if !ok || fromSession.ev.From != "lead" || fromSession.ev.AuthorID != "" {
		t.Fatalf("queued from a session = from %q author %q, want from lead and no author", fromSession.ev.From, fromSession.ev.AuthorID)
	}
	if err := driver.submitRead(t.Context(), inbound, exchange{}, nil); err != nil {
		t.Fatal(err)
	}
	fromGateway, ok := driver.queue.Take()
	if !ok || fromGateway.ev.AuthorID != "42" || fromGateway.ev.From != "" {
		t.Fatalf("queued from a gateway = author %q from %q, want author 42 and no from", fromGateway.ev.AuthorID, fromGateway.ev.From)
	}
}

func TestHumanFrameShowsWhoSentTheMessage(t *testing.T) {
	input := contracts.Event{T: eventwire.EventInput, Who: "tester", AuthorID: "42", From: "lead"}
	frame := humanFrame(input)
	if frame.T != eventwire.EventHuman || frame.AuthorID != "42" || frame.From != "lead" || frame.Who != "tester" {
		t.Fatalf("human frame = %+v, want the author identifier and the sending session", frame)
	}
}
