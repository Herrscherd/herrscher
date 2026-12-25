package host

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func TestDeferredWarningsKeepTheOrderOfTheLockHolders(t *testing.T) {
	gate := warntest.NewGate("blocker")
	t.Cleanup(gate.Open)
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: gate, teardownGrace: time.Second})
	if _, err := h.warnings.Write([]byte("blocker\n")); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}
	gate.AwaitWrite(t)

	h.lifecycle.Lock()
	h.deferWarning("first")
	h.sink.Enqueue([]byte("after the deferral\n"))
	second := warntest.Background(func() {
		h.lifecycle.Lock()
		h.deferWarning("second")
		h.releaseLifecycle()
	})
	h.releaseLifecycle()
	gate.Open()
	awaitWarning(t, &gate.Out, "second")
	<-second

	got := gate.Out.String()
	if first, next, last := strings.Index(got, "first"), strings.Index(got, "after the deferral"), strings.Index(got, "second"); first < 0 || first > next || next > last {
		t.Fatalf("the warning deferred under the lock came out after a later one:\n%s", got)
	}
}

func TestReleaseLifecycleSharesOneBudgetAcrossDeferredWarnings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const deferred = 20
		const budget = 50 * time.Millisecond
		gate := warntest.NewGate("frozen")
		t.Cleanup(gate.Open)
		h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: gate, teardownGrace: time.Second, warnBudget: budget})
		h.sink.Enqueue([]byte("frozen\n"))
		gate.AwaitWrite(t)

		h.lifecycle.Lock()
		for range deferred {
			h.deferWarning("stalled")
		}
		started := time.Now()
		h.releaseLifecycle()
		if elapsed := time.Since(started); elapsed != budget {
			t.Fatalf("releaseLifecycle took %v to release %d deferred warnings behind a frozen writer, want one shared budget of %v", elapsed, deferred, budget)
		}
	})
}
