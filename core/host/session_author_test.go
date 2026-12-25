package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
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

func TestHumanFrameShowsWhoSentTheMessage(t *testing.T) {
	input := contracts.Event{T: eventwire.EventInput, Who: "Ada", AuthorID: "42", From: "lead"}
	frame := humanFrame(input)
	if frame.T != eventwire.EventHuman || frame.AuthorID != "42" || frame.From != "lead" || frame.Who != "Ada" {
		t.Fatalf("human frame = %+v, want the author identifier and the sending session", frame)
	}
}
