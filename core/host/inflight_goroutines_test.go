package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestRepeatedStopsDoNotAccumulateWaiters(t *testing.T) {
	var out warntest.Buffer
	h := newInflightHub(t, "stop-"+turn.NewID(), 20*time.Millisecond, &out)
	end := h.acceptFails.Begin()
	defer end()

	h.awaitInFlight()
	before := warntest.GoroutinesCreatedIn("inflight.go", "inflight/group.go", "inflight/window.go")
	for range 50 {
		h.awaitInFlight()
	}
	if grown := warntest.GoroutinesCreatedIn("inflight.go", "inflight/group.go", "inflight/window.go") - before; grown > 5 {
		t.Fatalf("50 stops left %d goroutines behind", grown)
	}
}
