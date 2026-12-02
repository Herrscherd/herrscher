package probewire

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestProbeCarriesItsCallID(t *testing.T) {
	if got := Probe("c7"); got.T != EventProbe || got.Who != "c7" {
		t.Fatalf("Probe(c7) = %+v", got)
	}
}

func TestAnswerStampsTheRequestCall(t *testing.T) {
	answer := Answer(Probe("c7"), contracts.Event{T: EventSizes, Who: "other"})
	if answer.Who != "c7" || answer.T != EventSizes {
		t.Fatalf("Answer = %+v, want the request's call c7", answer)
	}
}

func TestIsFrameRecognisesOnlyTheProbeWire(t *testing.T) {
	for _, kind := range []string{EventProbe, EventSizes} {
		if !IsFrame(kind) {
			t.Fatalf("%s must be a probe frame", kind)
		}
	}
	for _, kind := range []string{"reply", "history_read", ""} {
		if IsFrame(kind) {
			t.Fatalf("%q must not be a probe frame", kind)
		}
	}
}
