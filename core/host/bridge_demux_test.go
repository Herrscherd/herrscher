package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func TestTurnFrameDuringAProbeReachesTheTurnReader(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	type probed struct {
		sizes []contracts.InjectedPart
		err   error
	}
	done := make(chan probed, 1)
	go func() {
		sizes, err := d.sizeContext(context.Background())
		done <- probed{sizes: sizes, err: err}
	}()
	request := <-toBridge
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "salut", Done: true}
	select {
	case frame := <-d.inbox:
		if frame.T != eventwire.EventReply || frame.Text != "salut" || !frame.Done {
			t.Fatalf("the turn reader got %+v, want the reply of the turn", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the turn reply sent during a probe never reached the turn reader")
	}
	fromBridge <- probewire.Answer(request, contracts.Event{T: probewire.EventSizes, Injected: []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 4}}})
	select {
	case result := <-done:
		if result.err != nil || len(result.sizes) != 1 || result.sizes[0].Tokens != 4 {
			t.Fatalf("probe = %+v, %v, want the one part the bridge answered", result.sizes, result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the probe did not receive its answer")
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "après la sonde", Done: true}
	select {
	case frame := <-d.inbox:
		if frame.Text != "après la sonde" {
			t.Fatalf("the probe answer leaked to the turn reader: %+v", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the turn reader never received the frame sent after the probe")
	}
}
