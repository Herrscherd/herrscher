package bridgecall

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func numberedEdits(prefix string, count int) []contracts.HistoryEdit {
	edits := make([]contracts.HistoryEdit, count)
	for index := range edits {
		edits[index] = contracts.HistoryEdit{CallID: prefix + strconv.Itoa(index), Action: contracts.PruneCall}
	}
	return edits
}

func TestAPruneTooLargeIsRefusedBeforeItIsSent(t *testing.T) {
	const wide = 110
	if raw := historywire.MaxPruneEdits * (wide + len(strconv.Itoa(historywire.MaxPruneEdits))); raw > historywire.ChunkLimit {
		t.Fatalf("the raw call ids weigh up to %d bytes: they must fit so that only their encoding does not", raw)
	}
	tests := []struct {
		name  string
		edits []contracts.HistoryEdit
		want  error
	}{
		{name: "too many edits", edits: numberedEdits("c", historywire.MaxPruneEdits+1), want: ErrTooManyEdits},
		{name: "ids too long", edits: numberedEdits(strings.Repeat("x", 200), historywire.MaxPruneEdits), want: historywire.ErrHistoryTooLarge},
		{name: "ids too long once encoded", edits: numberedEdits(strings.Repeat("x", wide), historywire.MaxPruneEdits), want: historywire.ErrHistoryTooLarge},
		{name: "the same call twice", edits: append(numberedEdits("c", 1), numberedEdits("c", 1)...), want: contracts.ErrInvalidHistoryEdit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBridge(t)
				started := time.Now()
				if _, err := b.PruneHistory(t.Context(), tc.edits); !errors.Is(err, tc.want) {
					t.Fatalf("PruneHistory = %v, want %v", err, tc.want)
				}
				if waited := time.Since(started); waited != 0 {
					t.Fatalf("the refusal came after %v: the prune was sent to the bridge", waited)
				}
			})
		})
	}
}

func TestThePruneSendsTheMaximumOfEditsInOneFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		done := ask(func() (contracts.PruneOutcome, error) {
			return b.PruneHistory(t.Context(), numberedEdits("c", historywire.MaxPruneEdits))
		})
		request := <-b.to
		pruneRequest := eventview.BodyAs[contracts.HistoryPruneEvent](request.Body)
		sent, err := historywire.DecodePrune(pruneRequest)
		if err != nil || len(sent) != historywire.MaxPruneEdits {
			t.Fatalf("frame = %d edits, %v, want %d in one frame", len(sent), err, historywire.MaxPruneEdits)
		}
		want := contracts.PruneOutcome{Edited: len(sent), CharsBefore: 9000, CharsAfter: 6000}
		pruned, err := historywire.Pruned(bridgelink.CallIDOf(request.Body), want)
		if err != nil {
			t.Fatal(err)
		}
		b.from <- contracts.Event{Body: pruned}
		if got := <-done; got.err != nil || got.value != want {
			t.Fatalf("PruneHistory = %+v, %v, want %+v", got.value, got.err, want)
		}
	})
}

func TestAHistoryCallIsBoundedByItsWaitAndByItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		done := b.startRead(t.Context())
		<-b.to
		if got := <-done; !errors.Is(got.err, ErrHistoryTimeout) {
			t.Fatalf("ReadHistory = %v, want ErrHistoryTimeout", got.err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		done = b.startRead(ctx)
		<-b.to
		if got := <-done; !errors.Is(got.err, context.DeadlineExceeded) || errors.Is(got.err, ErrHistoryTimeout) {
			t.Fatalf("ReadHistory = %v, want the deadline of its caller alone", got.err)
		}
		if b.givenUp != 2 {
			t.Fatalf("GiveUp ran %d times, want once for each call the bridge received", b.givenUp)
		}
	})
}

func TestAHistoryCallLeavesTheTurnItsFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBridge(t)
		b.sendTurnFrames(bridgelink.Backlog)
		done := b.startRead(t.Context())
		request := <-b.to
		b.from <- contracts.Event{Body: historywire.NoPort("stale")}
		b.from <- contracts.Event{Body: historywire.NoPort(bridgelink.CallIDOf(request.Body))}
		if got := <-done; !errors.Is(got.err, historywire.ErrNoHistoryEditor) {
			t.Fatalf("ReadHistory = %v, want the answer of the bridge ahead of the turn frames", got.err)
		}
		b.requireTurnFrames(t, bridgelink.Backlog)
		go func() { b.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "after"}} }()
		if frame := <-b.link.Frames(); eventview.Of(frame).Text != "after" {
			t.Fatalf("turn frame = %+v, want the one sent after the call", frame)
		}
	})
}
