package host

import (
	"errors"
	"io"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestProbeAtCeilingAfterSendReportsNothingApplied(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, bridgelink.Ceiling+16)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartLink(t.Context(), t, d)
	d.probeWait = time.Minute

	done := make(chan error, 1)
	go func() {
		_, err := d.sizeContext(t.Context())
		done <- err
	}()
	select {
	case <-toBridge:
	case <-time.After(2 * time.Second):
		t.Fatal("the probe never reached the bridge")
	}

	for i := range bridgelink.Ceiling {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	select {
	case err := <-done:
		if !errors.Is(err, bridgelink.ErrFull) {
			t.Fatalf("probe error = %v, want bridgelink.ErrFull", err)
		}
		if errors.Is(err, bridgelink.ErrFullAfterSend) {
			t.Fatal("a read-only probe reported that the bridge may have applied it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the probe stayed blocked at the turn queue ceiling until its deadline")
	}
}
