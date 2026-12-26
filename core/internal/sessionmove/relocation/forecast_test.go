package relocation_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestACheckRefusesWhatTheMoveRefuses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(w *world)
		want  error
	}{
		{"a session that does not exist", func(w *world) { w.gone = true }, errGone},
		{"a caller who may not write", func(w *world) { w.writerErr = errDenied }, errDenied},
		{"a session without a worktree", func(w *world) { w.session.Worktree = "" }, relocation.ErrScratch},
		{"a host closed to the session", func(w *world) { w.allowErr = errNoHost }, errNoHost},
		{"a session in a turn", func(w *world) { w.busyClaims = 1 }, relocation.ErrBusy},
		{"a full host", func(w *world) { w.reserveErr = errNoPlace }, errNoPlace},
		{"an account unknown to the host", func(w *world) { w.accountErr = errAccount }, errAccount},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(onOrigin())
			tc.setup(w)
			forecast := w.check(t, relocation.Request{Host: "spare"})
			if !errors.Is(forecast.Refusal, tc.want) || forecast.AfterTurn {
				t.Fatalf("forecast = %+v, want a refusal now with %v", forecast, tc.want)
			}
		})
	}
}

func TestACheckTellsWhenTheMoveWouldRun(t *testing.T) {
	for _, tc := range []struct {
		name       string
		busyClaims int
		request    relocation.Request
		afterTurn  bool
	}{
		{"at once for a session at rest", 0, relocation.Request{Host: "spare", Wait: true}, false},
		{"after the turn when the caller waits", 1, relocation.Request{Host: "spare", Wait: true}, true},
		{"after the turn of the session that asks", 1, relocation.Request{Host: "spare", Caller: "alpha"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(onOrigin())
			w.busyClaims = tc.busyClaims
			forecast := w.check(t, tc.request)
			if forecast.Refusal != nil || forecast.AfterTurn != tc.afterTurn {
				t.Fatalf("forecast = %+v, want no refusal and after turn %v", forecast, tc.afterTurn)
			}
		})
	}
}

func TestACheckRefusesTheOwnMoveOfASessionWhileTheDaemonStops(t *testing.T) {
	w := newWorld(onOrigin())
	mover := w.mover(t.Context())
	<-mover.Stopped()
	forecast := mover.Check(t.Context(), relocation.Request{Session: "alpha", Host: "spare", Caller: "alpha"})
	if !errors.Is(forecast.Refusal, relocation.ErrStopping) {
		t.Fatalf("refusal = %v, want ErrStopping", forecast.Refusal)
	}
}

func TestACheckReadsWhatTheMoveCarriesEvenWhenItIsRefused(t *testing.T) {
	w := newWorld(onOrigin())
	w.pending, w.busyClaims = true, 1
	w.carried = sessionmove.Uncommitted{Files: 3, Bytes: 14}
	forecast := w.check(t, relocation.Request{Host: "spare"})
	if !forecast.ApprovalPending || forecast.Uncommitted == nil || *forecast.Uncommitted != w.carried {
		t.Fatalf("forecast = %+v, want the pending approval and %+v", forecast, w.carried)
	}
}

func TestACheckLeavesOutTheFilesItCannotRead(t *testing.T) {
	remote := onOrigin()
	remote.Host = "elsewhere"
	for _, tc := range []struct {
		name    string
		session relocation.Session
		err     error
	}{
		{"on another machine", remote, nil},
		{"behind a failed reading", onOrigin(), errGone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(tc.session)
			w.carryErr = tc.err
			if forecast := w.check(t, relocation.Request{Host: "spare"}); forecast.Uncommitted != nil {
				t.Fatalf("uncommitted = %+v, want nothing", forecast.Uncommitted)
			}
		})
	}
}

func TestACallerWhoMayNotWriteLearnsNothingOfTheSession(t *testing.T) {
	w := newWorld(onOrigin())
	w.writerErr, w.pending = errDenied, true
	w.carried = sessionmove.Uncommitted{Files: 1, Bytes: 1}
	forecast := w.check(t, relocation.Request{Host: "spare"})
	if forecast.ApprovalPending || forecast.Uncommitted != nil {
		t.Fatalf("forecast = %+v, a refused caller learned the state of the session", forecast)
	}
}
