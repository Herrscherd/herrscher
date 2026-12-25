package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestTerminalReplyIsPublishedBeforeSeedRelease(t *testing.T) {
	from := make(chan contracts.Event, 1)
	replyCh := make(chan string, 1)
	releasedBeforeTerminal := false
	terminalPublished := false
	d := testDriver(driverNeeds{
		name:  "orchestrator",
		agent: "orchestrator",
		link:  bridgelink.New(make(chan contracts.Event, 1), from),
		publish: func(e contracts.Event) {
			if e.T == eventwire.EventReply && e.Done {
				terminalPublished = true
				select {
				case <-replyCh:
					releasedBeforeTerminal = true
				default:
				}
			}
		},
	})
	mustStartLink(t.Context(), t, d)
	d.signature.Open("turn-user")
	d.pendingReply = &awaitedReply{turnID: "turn-user", reply: replyCh}

	from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "Bonjour."}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("turn abandoned")
	}

	if !terminalPublished {
		t.Fatal("terminal reply was never published")
	}
	if releasedBeforeTerminal {
		t.Fatal("seed response was released before terminal publication")
	}
	select {
	case got := <-replyCh:
		if got != "Bonjour." {
			t.Fatalf("released seed response = %q, want %q", got, "Bonjour.")
		}
	default:
		t.Fatal("seed response was not released after the terminal reply")
	}
}
