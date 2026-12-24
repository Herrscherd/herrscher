package host

import (
	"errors"
	"io"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestCompactionEndsAtTheCeilingWithTheTypedError(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, turnFrameHardLimit+16)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.compactionWait = time.Minute

	done := make(chan error, 1)
	go func() {
		_, err := d.compactThroughBridge(t.Context(), contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
		done <- err
	}()
	select {
	case <-toBridge:
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction request never reached the bridge")
	}

	for i := range turnFrameHardLimit {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	select {
	case err := <-done:
		if !errors.Is(err, errTurnQueueFullAfterSend) {
			t.Fatalf("compaction error = %v, want errTurnQueueFullAfterSend", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction stayed blocked at the turn queue ceiling until its deadline")
	}

	fromBridge <- contracts.Event{T: compactwire.EventResult, Text: "late", Done: true}
	fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: "after"}
	deadline := time.After(2 * time.Second)
	for want := range turnFrameHardLimit + 1 {
		wanted := "after"
		if want < turnFrameHardLimit {
			wanted = strconv.Itoa(want)
		}
		select {
		case frame := <-d.inbox:
			if frame.Text != wanted {
				t.Fatalf("turn frame %d = %q, want %q: frames reordered or the late answer leaked", want, frame.Text, wanted)
			}
		case <-deadline:
			t.Fatalf("only %d of %d turn frames reached the inbox after the ceiling", want, turnFrameHardLimit+1)
		}
	}
}
