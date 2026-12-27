package host

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestRetireesGetAFreshWindowAfterTheInFlightWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out warntest.Buffer
		h := newInflightHub(t, "retiree-"+turn.NewID(), time.Second, &out)
		batch := h.newBatch()
		t.Cleanup(batch.cancel)

		time.Sleep(h.teardownGrace)
		done := make(chan struct{})
		time.AfterFunc(50*time.Millisecond, func() { close(done) })
		batch.retired = []retirement{{name: "retiree", live: liveSession{done: done}}}
		batch.await(h)

		if out.String() != "" {
			t.Fatalf("a retiree that finished within its own grace was reported as overrun: %q", out.String())
		}
	})
}
