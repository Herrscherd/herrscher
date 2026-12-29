package bridgecall

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func ignoreProgress(contracts.BackendEvent) {}

func TestALateReplyIsNotTakenByTheNextCompaction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		started := time.Now()
		given := b.askCompaction(t.Context(), ignoreProgress)
		first := <-b.to
		if got := <-given; !errors.Is(got.err, ErrCompactionTimeout) || !errors.Is(got.err, context.DeadlineExceeded) {
			t.Fatalf("first compaction = %v, want ErrCompactionTimeout at its deadline", got.err)
		}
		if waited := time.Since(started); waited != 10*time.Minute {
			t.Fatalf("the compaction was given up after %v, want 10 min", waited)
		}
		if b.givenUp != 1 {
			t.Fatalf("GiveUp ran %d times, want once", b.givenUp)
		}

		var details []string
		done := b.askCompaction(t.Context(), func(event contracts.BackendEvent) { details = append(details, event.Detail) })
		second := <-b.to
		if eventview.Of(second).Who == eventview.Of(first).Who {
			t.Fatalf("both compactions carry the call id %q", eventview.Of(first).Who)
		}
		b.from <- compactwire.Answer(first, contracts.Event{T: compactwire.EventProgress, Text: "stale"})
		b.from <- compactwire.Answer(first, contracts.Event{T: compactwire.EventResult, Text: "stale", Done: true})
		b.from <- compactwire.Answer(second, contracts.Event{T: compactwire.EventProgress, Text: "reading"})
		b.from <- compactwire.Answer(second, contracts.Event{T: compactwire.EventResult, Text: "ok", Done: true})
		if got := <-done; got.err != nil || got.value.Note != "ok" {
			t.Fatalf("second compaction = %+v, %v, want its own result", got.value, got.err)
		}
		if !slices.Equal(details, []string{"reading"}) {
			t.Fatalf("progress = %v, want the steps of the second compaction alone", details)
		}
	})
}

func TestACompactionReturnsWhileTheTurnIsBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		b.sendTurnFrames(bridgelink.Backlog)
		done := b.askCompaction(t.Context(), ignoreProgress)
		request := <-b.to
		b.from <- compactwire.Answer(request, contracts.Event{T: compactwire.EventResult, Text: "ok", Done: true})
		if got := <-done; got.err != nil {
			t.Fatalf("compaction = %v, want its result ahead of the turn frames", got.err)
		}
		b.requireTurnFrames(t, bridgelink.Backlog)
	})
}

func TestACompactionIsGivenUpWhenTheTurnIsTooFarBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		done := b.askCompaction(t.Context(), ignoreProgress)
		<-b.to
		b.sendTurnFrames(bridgelink.Ceiling)
		if got := <-done; !errors.Is(got.err, bridgelink.ErrFullAfterSend) {
			t.Fatalf("compaction = %v, want ErrFullAfterSend", got.err)
		}
		if b.givenUp != 1 {
			t.Fatalf("GiveUp ran %d times, want once", b.givenUp)
		}
		b.requireTurnFrames(t, bridgelink.Ceiling)
	})
}

func TestTheFailureOfTheBackendIsTheOneOfTheCompaction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		done := b.askCompaction(t.Context(), ignoreProgress)
		request := <-b.to
		b.from <- compactwire.Answer(request, compactwire.NoPort())
		if got := <-done; !errors.Is(got.err, compactwire.ErrNoCompactor) {
			t.Fatalf("compaction = %v, want ErrNoCompactor", got.err)
		}
		if b.givenUp != 0 {
			t.Fatalf("GiveUp ran %d times for an answered call, want none", b.givenUp)
		}
	})
}
