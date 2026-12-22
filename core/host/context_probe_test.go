package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type probeResult struct {
	sizes []contracts.InjectedPart
	err   error
}

func startProbe(t *testing.T) (chan contracts.Event, chan contracts.Event, chan probeResult, *sessionDriver) {
	t.Helper()
	toBridge := make(chan contracts.Event, 4)
	from := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	done := make(chan probeResult, 1)
	go func() {
		sizes, err := d.sizeContext(context.Background())
		done <- probeResult{sizes, err}
	}()
	return toBridge, from, done, d
}

func awaitProbeRequest(t *testing.T, toBridge chan contracts.Event) contracts.Event {
	t.Helper()
	select {
	case request := <-toBridge:
		return request
	case <-time.After(2 * time.Second):
		t.Fatal("the probe never reached the bridge")
	}
	return contracts.Event{}
}

func awaitProbeResult(t *testing.T, done chan probeResult) probeResult {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(2 * time.Second):
		t.Fatal("the probe never returned")
	}
	return probeResult{}
}

func TestContextProbeReturnsTheSizesTheBridgeAnswers(t *testing.T) {
	toBridge, from, done, _ := startProbe(t)
	request := awaitProbeRequest(t, toBridge)
	if request.T != probewire.EventProbe {
		t.Fatalf("request = %+v, want a probe", request)
	}
	want := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 12}, {Part: contracts.ContextIdentity, Tokens: 3}}
	from <- probewire.Answer(contracts.Event{Who: "stale"}, contracts.Event{T: probewire.EventSizes, Injected: []contracts.InjectedPart{{Part: contracts.ContextSkills, Tokens: 99}}})
	from <- contracts.Event{T: "reply", Who: request.Who, Done: true}
	from <- probewire.Answer(request, contracts.Event{T: probewire.EventSizes, Injected: want})
	result := awaitProbeResult(t, done)
	if result.err != nil || !slices.EqualFunc(result.sizes, want, sameSizes) {
		t.Fatalf("probe = %+v, want %+v from the answer of its own call", result, want)
	}
}

func TestContextProbeEndsWhenTheBridgeHangsUp(t *testing.T) {
	toBridge, _, done, d := startProbe(t)
	awaitProbeRequest(t, toBridge)
	close(d.hangup)
	if result := awaitProbeResult(t, done); !errors.Is(result.err, errBridgeGone) {
		t.Fatalf("probe error = %v, want errBridgeGone", result.err)
	}
}

func TestContextProbeGivesUpAsBusyWithoutInterruptingTheTurn(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	from := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.probeWait = 20 * time.Millisecond
	done := make(chan probeResult, 1)
	go func() {
		sizes, err := d.sizeContext(context.Background())
		done <- probeResult{sizes, err}
	}()
	awaitProbeRequest(t, toBridge)
	if result := awaitProbeResult(t, done); !errors.Is(result.err, errContextBusy) {
		t.Fatalf("probe error = %v, want errContextBusy", result.err)
	}
	select {
	case sent := <-toBridge:
		t.Fatalf("a busy probe sent %+v to the bridge, want nothing: an interrupt would stop the turn", sent)
	default:
	}
}

func TestEncodeContextSizesIsTheJSONOfTheParts(t *testing.T) {
	parts := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 1200, Items: new(2), Keys: []string{"m1", "m2"}}}
	raw, err := encodeContextSizes(parts)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var back []contracts.InjectedPart
	if err := json.Unmarshal([]byte(raw), &back); err != nil || !slices.EqualFunc(back, parts, sameSizes) {
		t.Fatalf("encoded %q decodes to %+v (%v), want %+v", raw, back, err, parts)
	}
}

func TestProbeAnswerIsNotRelayedToGatewaysDuringATurn(t *testing.T) {
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	var relayed []contracts.Event
	d.emitTap = func(event contracts.Event) { relayed = append(relayed, event) }
	answer := probewire.Answer(probewire.Probe("c3"), contracts.Event{T: probewire.EventSizes})
	if live := d.relayTurnEvent(context.Background(), &tokenGuard{}, answer, 5); live != 5 || len(relayed) != 0 {
		t.Fatalf("a probe answer during a turn was relayed %+v (live %d)", relayed, live)
	}
}

func sameSizes(got, want contracts.InjectedPart) bool {
	return got.Part == want.Part && got.Tokens == want.Tokens && sameCount(got.Items, want.Items) && slices.Equal(got.Keys, want.Keys)
}

func sameCount(got, want *int) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}
