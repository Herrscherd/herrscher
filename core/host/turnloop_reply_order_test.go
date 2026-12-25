package host

import (
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestTerminalReplyIsPublishedBeforeSeedRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		from := make(chan contracts.Event, 1)
		released := make(chan string, 1)
		releasedAtPublication := 0
		published := false
		d := testDriver(driverNeeds{
			name:  "orchestrator",
			agent: "orchestrator",
			link:  bridgelink.New(make(chan contracts.Event, 1), from),
			publish: func(event contracts.Event) {
				if event.T == eventwire.EventReply && event.Done {
					published = true
					synctest.Wait()
					releasedAtPublication = len(released)
				}
			},
		})
		mustStartLink(t.Context(), t, d)
		go func() {
			reply, err := d.backlog.Ask(t.Context(), "dis bonjour", "turn-user")
			if err != nil {
				t.Errorf("the seed failed: %v", err)
			}
			released <- reply
		}()
		synctest.Wait()
		d.signature.Open("turn-user")

		from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "Bonjour."}
		if !d.awaitTurn(t.Context(), tokenGuard{}) {
			t.Fatal("turn abandoned")
		}
		if !published {
			t.Fatal("terminal reply was never published")
		}
		if releasedAtPublication != 0 {
			t.Fatal("seed response was released before terminal publication")
		}
		if got := <-released; got != "Bonjour." {
			t.Fatalf("released seed response = %q, want %q", got, "Bonjour.")
		}
	})
}
