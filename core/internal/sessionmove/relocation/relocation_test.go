package relocation_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestAMoveRecordsTheDestinationAndRestartsTheSessionThere(t *testing.T) {
	w := newWorld(onOrigin())
	receipt, err := w.move(t, "spare")
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if !receipt.Resumed || receipt.Postponed || receipt.OriginLeft != nil {
		t.Fatalf("receipt = %+v, want a finished move that kept its conversation", receipt)
	}
	want := onOrigin()
	want.Host, want.Worktree = "spare", destinationTree
	if w.session != want {
		t.Fatalf("session = %+v, want %+v", w.session, want)
	}
	if !slices.Equal(w.restarts, []string{"spare"}) || w.handed != 0 {
		t.Fatalf("restarts = %v, hand overs = %d: a resumed session restarts once and is handed nothing", w.restarts, w.handed)
	}
	steps := []string{"origin transcript", "destination prepare", "destination receive", "destination apply", "destination deposit", "origin retire"}
	if got := w.steps.told(); !slices.Equal(got, steps) {
		t.Fatalf("steps = %v, want %v", got, steps)
	}
	if w.reserved != 1 || w.places != 0 || w.held != 0 {
		t.Fatalf("places taken %d and left %d, session held %d time(s): want one place, given back", w.reserved, w.places, w.held)
	}
}

func TestAMoveBackToThisMachineNamesNoHost(t *testing.T) {
	session := onOrigin()
	session.Host, session.Worktree = "spare", destinationTree
	w := newWorld(session)
	if _, err := w.move(t, ""); err != nil {
		t.Fatalf("move back: %v", err)
	}
	if w.session != onOrigin() {
		t.Fatalf("session = %+v, want it on this machine", w.session)
	}
}

func TestASessionThatCannotResumeIsHandedItsConversation(t *testing.T) {
	w := newWorld(onOriginAs(unresumable))
	receipt, err := w.move(t, "spare")
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if receipt.Resumed || w.session.ResumeToken != "" {
		t.Fatalf("resumed = %v, token = %q: the session starts a new conversation", receipt.Resumed, w.session.ResumeToken)
	}
	if w.handed != 1 || !slices.Equal(w.restarts, []string{"spare"}) {
		t.Fatalf("hand overs = %d, restarts = %v, want one of each on the destination", w.handed, w.restarts)
	}
	steps := w.steps.told()
	if slices.Contains(steps, "origin transcript") || slices.Contains(steps, "destination deposit") {
		t.Fatalf("steps = %v, no transcript may travel", steps)
	}
}

func TestAMoveRefusedByTheAccountTouchesNeitherSide(t *testing.T) {
	session := onOrigin()
	session.Account = "perso"
	w := newWorld(session)
	w.accountErr = errAccount
	if _, err := w.move(t, "spare"); !errors.Is(err, errAccount) {
		t.Fatalf("move err = %v, want the refusal of the account", err)
	}
	if want := []string{"perso@spare"}; !slices.Equal(w.checked, want) {
		t.Fatalf("accounts checked = %v, want %v", w.checked, want)
	}
	if steps := w.steps.told(); len(steps) != 0 || len(w.restarts) != 0 || w.session != session {
		t.Fatalf("a refused move acted: steps %v, restarts %v, session %+v", steps, w.restarts, w.session)
	}
	if w.held != 0 || w.places != 0 {
		t.Fatalf("a refused move still holds the session %d time(s) and %d place(s)", w.held, w.places)
	}
}

func TestAMoveIsRefusedBeforeItTouchesAnything(t *testing.T) {
	scratch := onOrigin()
	scratch.Worktree = ""
	nested := onOrigin()
	nested.RunDir = originTree + "/sub"
	for _, tc := range []struct {
		name    string
		session relocation.Session
		host    string
		caller  string
		arrange func(w *world)
		want    error
	}{
		{"a session that does not exist", onOrigin(), "spare", "", func(w *world) { w.gone = true }, errGone},
		{"a caller who may not write", onOrigin(), "spare", "", func(w *world) { w.writerErr = errDenied }, errDenied},
		{"the machine it already runs on", onOrigin(), "", "", nil, relocation.ErrSameHost},
		{"a scratch session", scratch, "spare", "", nil, relocation.ErrScratch},
		{"a scratch session, from its own turn", scratch, "spare", "alpha", nil, relocation.ErrScratch},
		{"an agent in a subdirectory", nested, "spare", "", nil, relocation.ErrRunDir},
		{"a host that may not hold it", onOrigin(), "nowhere", "", func(w *world) { w.allowErr = errNoHost }, errNoHost},
		{"a session in a turn", onOrigin(), "spare", "", func(w *world) { w.busyClaims = 1 }, relocation.ErrBusy},
		{"a full host", onOrigin(), "spare", "", func(w *world) { w.reserveErr = errNoPlace }, errNoPlace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(tc.session)
			if tc.arrange != nil {
				tc.arrange(w)
			}
			receipt, err := w.mover(t.Context()).Move(t.Context(), relocation.Request{Session: "alpha", Host: tc.host, Caller: tc.caller})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if receipt != (relocation.Receipt{}) {
				t.Fatalf("receipt = %+v, a refused move has none", receipt)
			}
			w.requireUntouched(t)
		})
	}
}

func TestAMoveThatStopsLeavesTheSessionOnItsOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		backend  string
		arrange  func(w *world)
		want     error
		restarts []string
	}{
		{"the work does not apply", onOrigin().Backend, func(w *world) { w.destination.applyErr = sessionmove.ErrHeadMismatch }, sessionmove.ErrHeadMismatch, nil},
		{"the bundle has another digest", onOrigin().Backend, func(w *world) { w.destination.digest = "tampered" }, sessionmove.ErrDigestMismatch, nil},
		{"the session does not start there", onOrigin().Backend, func(w *world) { w.unstartable = "spare" }, errStart, []string{"spare", ""}},
		{"the conversation is not taken", unresumable, func(w *world) { w.refusesHand = true }, relocation.ErrHandOverRefused, []string{"spare", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(onOriginAs(tc.backend))
			tc.arrange(w)
			_, err := w.move(t, "spare")
			if !errors.Is(err, relocation.ErrFailed) || !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want ErrFailed wrapping %v", err, tc.want)
			}
			w.requireOnOrigin(t)
			if !slices.Equal(w.restarts, tc.restarts) {
				t.Fatalf("restarts = %v, want %v", w.restarts, tc.restarts)
			}
		})
	}
}

func TestAMoveThatCannotBeTakenBackKeepsTheDestination(t *testing.T) {
	w := newWorld(onOrigin())
	w.unstartable, w.stuck = "spare", true
	_, err := w.move(t, "spare")
	if _, found := errors.AsType[*relocation.LeftAtDestinationError](err); !found {
		t.Fatalf("err = %v, want a *LeftAtDestinationError", err)
	}
	for _, want := range []error{relocation.ErrFailed, sessionmove.ErrStateAtDestination, errStart, errRecord} {
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want it to wrap %v", err, want)
		}
	}
	if w.session.Host != "spare" {
		t.Fatalf("session host = %q, it stays recorded on the destination", w.session.Host)
	}
	for _, step := range []string{"destination discard", "destination retire", "origin retire"} {
		if slices.Contains(w.steps.told(), step) {
			t.Fatalf("steps = %v, neither side may be emptied", w.steps.told())
		}
	}
}

func TestAMoveThatWaitsRunsOnceTheTurnEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(onOrigin())
		w.busyClaims = 3
		if _, err := w.mover(t.Context()).Move(t.Context(), relocation.Request{Session: "alpha", Host: "spare", Wait: true}); err != nil {
			t.Fatalf("waiting move: %v", err)
		}
		if w.claims != 4 || w.session.Host != "spare" {
			t.Fatalf("claims = %d, host = %q, want the move to run at the first free claim", w.claims, w.session.Host)
		}
	})
}

func TestAMoveThatWaitsGivesUpAtItsLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(onOrigin())
		w.busyClaims = int(relocation.WaitLimit/time.Millisecond) + 1
		asked := time.Now()
		_, err := w.mover(t.Context()).Move(t.Context(), relocation.Request{Session: "alpha", Host: "spare", Wait: true})
		if !errors.Is(err, relocation.ErrBusy) {
			t.Fatalf("err = %v, want ErrBusy", err)
		}
		if waited := time.Since(asked); waited != relocation.WaitLimit {
			t.Fatalf("waited %v, want %v", waited, relocation.WaitLimit)
		}
		w.requireUntouched(t)
	})
}

func TestAMoveThatWaitsStopsWithItsCaller(t *testing.T) {
	w := newWorld(onOrigin())
	w.busyClaims = 1
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := w.mover(t.Context()).Move(ctx, relocation.Request{Session: "alpha", Host: "spare", Wait: true})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
	w.requireUntouched(t)
}
