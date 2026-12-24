package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestTerminalReplyIsPublishedBeforeSeedRelease(t *testing.T) {
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "orchestrator", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.agent = "orchestrator"
	d.activeTurnID = "turn-user"
	replyCh := make(chan string, 1)
	d.pendingReply = &awaitedReply{turnID: "turn-user", reply: replyCh}
	releasedBeforeTerminal := false
	terminalPublished := false
	d.emitTap = func(e contracts.Event) {
		if e.T == eventwire.EventReply && e.Done {
			terminalPublished = true
			select {
			case <-replyCh:
				releasedBeforeTerminal = true
			default:
			}
		}
	}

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
