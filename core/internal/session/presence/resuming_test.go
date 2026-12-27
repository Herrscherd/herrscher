package presence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

var errUnsaved = errors.New("not saved")

func reprises(r *rig) map[string]func(name string) error {
	return map[string]func(string) error{
		"Resume":            r.Resume,
		"RestartWithResume": func(name string) error { return r.RestartWithResume(name, "conversation") },
	}
}

func assertRefusedReprises(t *testing.T, r *rig, name string, want error) {
	t.Helper()
	for title, reprise := range reprises(r) {
		if err := reprise(name); !errors.Is(err, want) {
			t.Fatalf("%s = %v, want %v", title, err, want)
		}
	}
	if started := r.bridges.started.all(); len(started) != 0 || r.isLive(name) {
		t.Fatalf("a refused reprise started %v", started)
	}
}

func TestResumeBringsBackAnArchivedSessionAndFreesItsPlace(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "shelved")
	r.records.archive("shelved")
	var claimed, released int
	r.records.claim = func(string) (func(), error) {
		claimed++
		return func() { released++ }, nil
	}

	if err := r.Resume("shelved"); err != nil {
		t.Fatal(err)
	}

	if sess, _ := r.records.Find("shelved"); sess.Archived || !r.isLive("shelved") {
		t.Fatalf("after the resume, archived = %v and live = %v", sess.Archived, r.isLive("shelved"))
	}
	if claimed != 1 || released != 1 || r.records.releases() != 1 {
		t.Fatalf("folder claimed %d and released %d, place released %d, want 1 each", claimed, released, r.records.releases())
	}
}

func TestResumeWhoseReturnIsNotSavedStartsNothing(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "unsaved")
	r.records.archive("unsaved")
	r.records.reserve = func(_ context.Context, name string) (Place, error) {
		return &testPlace{book: r.records, name: name, unsaved: errUnsaved}, nil
	}

	if err := r.Resume("unsaved"); !errors.Is(err, errUnsaved) {
		t.Fatalf("Resume = %v, want the error of the write", err)
	}
	if started := r.bridges.started.all(); len(started) != 0 || r.isLive("unsaved") {
		t.Fatalf("a resume that was not saved started %v", started)
	}
	if r.records.releases() != 1 {
		t.Fatalf("the place of the refused resume was released %d times, want 1", r.records.releases())
	}
}

func TestResumeStopsWaitingForItsPlaceWhenTheDaemonStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopped := make(chan struct{})
		r := newRig(t, func(setup *rigSetup) { setup.Stopped = stopped })
		mustPut(r.records, "waiting")
		r.records.reserve = func(ctx context.Context, _ string) (Place, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		resumed := make(chan error, 1)
		go func() { resumed <- r.Resume("waiting") }()
		synctest.Wait()

		close(stopped)

		if err := <-resumed; !errors.Is(err, context.Canceled) {
			t.Fatalf("Resume = %v, want its wait ended by the stop", err)
		}
	})
}

func TestARepriseOfAnUnknownSessionIsRefused(t *testing.T) {
	r := newRig(t)
	operations := reprises(r)
	operations["RestartBridge"] = r.RestartBridge
	for title, operate := range operations {
		if notFound, ok := errors.AsType[*roster.NotFoundError](operate("absent")); !ok || notFound.Name != "absent" {
			t.Errorf("%s of an unknown session = %v, want it not found by its name", title, notFound)
		}
	}
}

func TestRestartWithResumeReplacesTheRunningSessionAndKeepsItsConversation(t *testing.T) {
	r := newRig(t)
	openAll(t, r, "rewound")
	before := r.records.lastRoom("rewound")

	if err := r.RestartWithResume("rewound", "earlier"); err != nil {
		t.Fatal(err)
	}

	if !isClosed(before.left) || !r.isLive("rewound") || len(r.records.opened("rewound")) != 2 {
		t.Fatal("the running session was not replaced by a new one")
	}
	if sess, _ := r.records.Find("rewound"); sess.Bridge.ResumeToken != "earlier" {
		t.Fatalf("recorded conversation = %q, want the one asked for", sess.Bridge.ResumeToken)
	}
}

func TestRestartBridgeTouchesOnlyASessionThatRuns(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "down")
	openAll(t, r, "running")

	for _, name := range []string{"down", "running"} {
		if err := r.RestartBridge(name); err != nil {
			t.Fatal(err)
		}
	}

	if got := r.bridges.restarted.all(); !slices.Equal(got, []string{"running"}) {
		t.Fatalf("restarted bridges = %v, want only the one that runs", got)
	}
}

func missingFolder(t *testing.T, r *rig, name string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "gone")
	mustPut(r.records, name)
	r.records.change(name, func(sess *Session) { sess.Bridge.Dir = folder })
	return folder
}

func pausedReason(r *rig, name string) pause.Reason {
	sess, _ := r.records.Find(name)
	return sess.Paused
}

func TestASessionWhoseFolderIsGoneIsPausedAndRefused(t *testing.T) {
	r := newRig(t)
	missingFolder(t, r, "homeless")

	reconcileNow(t, r)

	if got := pausedReason(r, "homeless"); got != pause.WorkdirGone {
		t.Fatalf("paused = %v, want the session paused for its missing folder", got)
	}
	assertRefusedReprises(t, r, "homeless", ErrWorkdirGone)
}

func TestAFolderThatComesBackLiftsOnlyItsOwnPause(t *testing.T) {
	cases := map[string]struct{ before, during, after pause.Reason }{
		"not paused":        {during: pause.WorkdirGone},
		"paused for budget": {before: pause.Cost, during: pause.Cost, after: pause.Cost},
	}
	for title, paused := range cases {
		t.Run(title, func(t *testing.T) {
			r := newRig(t)
			folder := missingFolder(t, r, "homeless")
			r.records.change("homeless", func(sess *Session) { sess.Paused = paused.before })

			reconcileNow(t, r)
			if got := pausedReason(r, "homeless"); got != paused.during {
				t.Fatalf("paused while the folder is gone = %v, want %v", got, paused.during)
			}

			if err := os.MkdirAll(folder, 0o750); err != nil {
				t.Fatal(err)
			}
			reconcileNow(t, r)
			if got := pausedReason(r, "homeless"); got != paused.after {
				t.Fatalf("paused once the folder is back = %v, want %v", got, paused.after)
			}
			if got := r.bridges.started.all(); len(got) != 1 {
				t.Fatalf("started bridges = %v, want the session started once its folder is back", got)
			}
		})
	}
}

func TestAStaleFolderPauseDoesNotLiftABudgetPause(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "homeless")
	stale, _ := r.records.Find("homeless")
	stale.Paused = pause.WorkdirGone
	r.records.change("homeless", func(sess *Session) { sess.Paused = pause.Cost })

	if err := r.admitWorkdir(stale); err != nil {
		t.Fatalf("admitting a session whose folder is there = %v", err)
	}
	if got := pausedReason(r, "homeless"); got != pause.Cost {
		t.Fatalf("paused = %v, want the budget pause kept against a stale snapshot", got)
	}
}
