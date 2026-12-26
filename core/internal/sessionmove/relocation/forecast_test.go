package relocation_test

import (
	"errors"
	"testing"
	"time"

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

func TestACheckNamesTheAgentOfTheDestinationWhenItAnswers(t *testing.T) {
	installed, available := true, false
	w := newWorld(onOrigin())
	w.agentKnown, w.agent = true, relocation.Agent{Name: "vendor", Installed: &installed, Account: "perso", AccountAvailable: &available}
	forecast := w.check(t, relocation.Request{Host: "spare"})
	if forecast.Agent == nil || *forecast.Agent != w.agent {
		t.Fatalf("agent = %+v, want %+v", forecast.Agent, w.agent)
	}
}

func TestACheckLeavesOutTheAgentOfAHostThatDoesNotAnswer(t *testing.T) {
	w := newWorld(onOrigin())
	if forecast := w.check(t, relocation.Request{Host: "spare"}); forecast.Agent != nil {
		t.Fatalf("agent = %+v, want nothing from a host that does not answer", forecast.Agent)
	}
}

func TestACallerWhoMayNotWriteLearnsNothingOfTheAgent(t *testing.T) {
	w := newWorld(onOrigin())
	w.agentKnown, w.writerErr = true, errDenied
	if forecast := w.check(t, relocation.Request{Host: "spare"}); forecast.Agent != nil {
		t.Fatalf("agent = %+v, a refused caller learned the destination", forecast.Agent)
	}
}

func TestACheckSaysTheConversationResumesOnlyWhenTheMoveWouldRun(t *testing.T) {
	for _, tc := range []struct {
		name    string
		session relocation.Session
		setup   func(w *world)
		want    bool
	}{
		{"a resumable session that moves at once", onOrigin(), func(*world) {}, true},
		{"a session whose backend cannot resume", onOriginAs(unresumable), func(*world) {}, false},
		{"a session without a token", withoutToken(onOrigin()), func(*world) {}, false},
		{"a refused move", onOrigin(), func(w *world) { w.allowErr = errNoHost }, false},
		{"a move that waits for the turn", onOrigin(), func(w *world) { w.busyClaims = 1 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(tc.session)
			tc.setup(w)
			forecast := w.check(t, relocation.Request{Host: "spare", Wait: true})
			if forecast.Resumes != tc.want {
				t.Fatalf("resumes = %v, want %v (forecast %+v)", forecast.Resumes, tc.want, forecast)
			}
		})
	}
}

func TestACheckWaitsForTheTurnAndEstimatesWhatRemains(t *testing.T) {
	start := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name        string
		measured    bool
		last        time.Duration
		wantSeconds time.Duration
		estimated   bool
	}{
		{"a turn that has a known length", true, 30 * time.Second, 20 * time.Second, true},
		{"a turn that overruns its last length", true, 5 * time.Second, 0, false},
		{"a session with no turn measured yet", false, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(onOrigin())
			w.busyClaims, w.turnRunning, w.turnStarted = 1, true, start
			w.now, w.lastTurn, w.turnMeasured = start.Add(10*time.Second), tc.last, tc.measured
			forecast := w.check(t, relocation.Request{Host: "spare", Caller: "alpha"})
			if forecast.Awaited == nil || forecast.Awaited.Session != "alpha" {
				t.Fatalf("awaited = %+v, want the wait for alpha", forecast.Awaited)
			}
			if forecast.Awaited.Estimated != tc.estimated || forecast.Awaited.Remaining != tc.wantSeconds {
				t.Fatalf("awaited = %+v, want remaining %v estimated %v", forecast.Awaited, tc.wantSeconds, tc.estimated)
			}
		})
	}
}

func TestACheckTellsNothingOfTheWaitWhenTheMoveRunsAtOnce(t *testing.T) {
	w := newWorld(onOrigin())
	if forecast := w.check(t, relocation.Request{Host: "spare"}); forecast.Awaited != nil {
		t.Fatalf("awaited = %+v, want none for a move that runs at once", forecast.Awaited)
	}
}
