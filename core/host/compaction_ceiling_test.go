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
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestCompactionEndsAtTheCeilingWithTheTypedError(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, bridgelink.Ceiling+16)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartLink(t.Context(), t, d)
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

	for i := range bridgelink.Ceiling {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	select {
	case err := <-done:
		if !errors.Is(err, bridgelink.ErrFullAfterSend) {
			t.Fatalf("compaction error = %v, want bridgelink.ErrFullAfterSend", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction stayed blocked at the turn queue ceiling until its deadline")
	}

	fromBridge <- contracts.Event{T: compactwire.EventResult, Text: "late", Done: true}
	fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: "after"}
	deadline := time.After(2 * time.Second)
	for want := range bridgelink.Ceiling + 1 {
		wanted := "after"
		if want < bridgelink.Ceiling {
			wanted = strconv.Itoa(want)
		}
		select {
		case frame := <-d.link.Frames():
			if frame.Text != wanted {
				t.Fatalf("turn frame %d = %q, want %q: frames reordered or the late answer leaked", want, frame.Text, wanted)
			}
		case <-deadline:
			t.Fatalf("only %d of %d turn frames reached the inbox after the ceiling", want, bridgelink.Ceiling+1)
		}
	}
}

func TestDemuxStoppedHasItsOwnCompactReason(t *testing.T) {
	reason, ok := knownCompactFailure(bridgelink.ErrStopped)
	if !ok || reason != eventwire.CompactReasonDemuxStopped {
		t.Fatalf("knownCompactFailure(bridgelink.ErrStopped) = %q, %v, want %q, true", reason, ok, eventwire.CompactReasonDemuxStopped)
	}
	key, ok := compactNoteKey("compaction.demux_stopped")
	if !ok || key != clitext.HostFaultDemuxStopped {
		t.Fatalf("compactNoteKey(demux_stopped) = %q, %v, want %q, true", key, ok, clitext.HostFaultDemuxStopped)
	}
}
