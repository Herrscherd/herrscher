package bridgecall

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func sizesFrame(callID string, tokens int) contracts.Event {
	return contracts.Event{Body: contracts.ContextSizesEvent{CallID: callID, Injected: []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: tokens}}}}
}

func TestTheSizesAreTheOnesTheBridgeAnswersToThisCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		done := b.askSizes(t.Context())
		request := <-b.to
		if _, isProbe := request.Body.(contracts.ContextProbeEvent); !isProbe {
			t.Fatalf("request = %+v, want a probe", request)
		}
		callID := bridgelink.CallIDOf(request.Body)
		b.from <- sizesFrame("stale", 99)
		b.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "0"}}
		b.from <- sizesFrame(callID, 4)
		if got := <-done; got.err != nil || len(got.value) != 1 || got.value[0].Tokens != 4 {
			t.Fatalf("Sizes = %+v, %v, want the answer to its own call", got.value, got.err)
		}
		b.requireTurnFrames(t, 1)
	})
}

func TestAMeasureThatEndsNeverInterruptsTheTurn(t *testing.T) {
	tests := []struct {
		name string
		end  func(b *bridge, cancel context.CancelFunc)
		want error
	}{
		{name: "nobody answers", end: func(*bridge, context.CancelFunc) {}, want: ErrContextBusy},
		{name: "the bridge hangs up", end: func(b *bridge, _ context.CancelFunc) { b.link.HangUp() }, want: bridgelink.ErrGone},
		{name: "the caller leaves", end: func(_ *bridge, cancel context.CancelFunc) { cancel() }, want: context.Canceled},
		{name: "the turn is too far behind", end: func(b *bridge, _ context.CancelFunc) { b.sendTurnFrames(bridgelink.Ceiling) }, want: bridgelink.ErrFull},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBridge(t)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				done := b.askSizes(ctx)
				<-b.to
				tc.end(b, cancel)
				got := <-done
				if !errors.Is(got.err, tc.want) || errors.Is(got.err, bridgelink.ErrFullAfterSend) {
					t.Fatalf("Sizes = %v, want %v", got.err, tc.want)
				}
				if b.givenUp != 0 {
					t.Fatalf("GiveUp ran %d times for a measure, want none", b.givenUp)
				}
			})
		})
	}
}
