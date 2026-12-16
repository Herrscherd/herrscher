package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestMarshalWireEventWritesAtMsOnlyWhenStamped(t *testing.T) {
	stamped, err := marshalWireEvent(wireEvent{Session: "s1", Seq: 3, Event: contracts.Event{T: eventwire.EventHuman, Text: "q", AtMillis: 1795000000123}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stamped), `"at_ms":1795000000123`) {
		t.Fatalf("stamped line = %s, want the at_ms key with the publication instant", stamped)
	}

	unstamped, err := marshalWireEvent(wireEvent{Session: "s1", Seq: 4, Event: contracts.Event{T: eventwire.EventHuman, Text: "q"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unstamped), `"at_ms"`) {
		t.Fatalf("unstamped line = %s, want no at_ms key", unstamped)
	}
}
