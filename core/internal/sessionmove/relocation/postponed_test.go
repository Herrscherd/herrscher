package relocation_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

const turnLength = time.Minute

func ownMove(host string) relocation.Request {
	return relocation.Request{Session: "alpha", Host: host, Caller: "alpha"}
}

func inATurn() *world {
	w := newWorld(onOrigin())
	w.busyClaims = int(turnLength / (200 * time.Millisecond))
	return w
}

func mustPostpone(t *testing.T, mover *relocation.Mover, host string) {
	t.Helper()
	receipt, err := mover.Move(t.Context(), ownMove(host))
	if err != nil || receipt != (relocation.Receipt{Postponed: true}) {
		t.Fatalf("receipt = %+v, err = %v, want a postponed move", receipt, err)
	}
}

func TestASessionThatMovesItselfMovesOnceItsTurnEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := inATurn()
		mustPostpone(t, w.mover(t.Context()), "spare")
		synctest.Wait()
		w.requireUntouched(t)
		time.Sleep(turnLength + time.Second)
		synctest.Wait()
		if w.session.Host != "spare" || !slices.Equal(w.restarts, []string{"spare"}) {
			t.Fatalf("host = %q, restarts = %v, want the session moved after its turn", w.session.Host, w.restarts)
		}
		if len(w.failures) != 0 {
			t.Fatalf("failures = %v, a move that succeeds reports none", w.failures)
		}
	})
}

func TestAPostponedMoveChecksAgainWhenItRuns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(w *world)
		want    error
	}{
		{"the session is already there", func(w *world) { w.session.Host = "spare" }, relocation.ErrSameHost},
		{"the session is gone", func(w *world) { w.gone = true }, errGone},
		{"the host may no longer hold it", func(w *world) { w.allowErr = errNoHost }, errNoHost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := inATurn()
				mustPostpone(t, w.mover(t.Context()), "spare")
				synctest.Wait()
				w.arrange(tc.arrange)
				time.Sleep(turnLength + time.Second)
				synctest.Wait()
				w.requireUntouched(t)
				if len(w.failures) != 1 || !errors.Is(w.failures[0], tc.want) {
					t.Fatalf("failures = %v, want one %v", w.failures, tc.want)
				}
			})
		})
	}
}

func TestASessionHasOnePostponedMoveAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := inATurn()
		mover := w.mover(t.Context())
		mustPostpone(t, mover, "spare")
		if _, err := mover.Move(t.Context(), ownMove("third")); !errors.Is(err, relocation.ErrPending) {
			t.Fatalf("second move = %v, want ErrPending", err)
		}
		time.Sleep(turnLength + time.Second)
		synctest.Wait()
		mustPostpone(t, mover, "third")
		synctest.Wait()
		if w.session.Host != "third" {
			t.Fatalf("host = %q, want the move asked once the first had run", w.session.Host)
		}
	})
}

func TestStoppingWaitsForThePostponedMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := inATurn()
		reported := make(chan struct{})
		w.onFailure = func() { <-reported }
		lifetime, stop := context.WithCancel(t.Context())
		mover := w.mover(lifetime)
		mustPostpone(t, mover, "spare")
		stop()
		stopped := mover.Stopped()
		synctest.Wait()
		early := closed(stopped)
		close(reported)
		<-stopped
		if early {
			t.Fatal("the mover stopped while a postponed move was still running")
		}
		if len(w.failures) != 1 || !errors.Is(w.failures[0], context.Canceled) {
			t.Fatalf("failures = %v, want the cancellation of the postponed move", w.failures)
		}
		w.requireUntouched(t)
	})
}

func closed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func TestAStoppedMoverPostponesNothing(t *testing.T) {
	w := newWorld(onOrigin())
	mover := w.mover(t.Context())
	<-mover.Stopped()
	receipt, err := mover.Move(t.Context(), ownMove("spare"))
	if !errors.Is(err, relocation.ErrStopping) || receipt != (relocation.Receipt{}) {
		t.Fatalf("receipt = %+v, err = %v, want ErrStopping alone", receipt, err)
	}
	w.requireUntouched(t)
}
