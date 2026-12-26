package sessionview_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/board"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type boardOf struct {
	working string
	waiting map[string]bool
	seenAt  time.Time
}

func (r *rig) board(shown boardOf) *sessionview.Board {
	return sessionview.NewBoard(sessionview.BoardNeeds{
		Store:    r.store,
		Tallies:  r.tallies,
		Journals: r.journals,
		Branches: r.branches,
		Working:  func(name string) bool { return name == shown.working },
		Waiting:  func() map[string]bool { return shown.waiting },
		SeenAt:   func(string) time.Time { return shown.seenAt },
	})
}

func rowOf(t *testing.T, rows []board.Row, name string) board.Row {
	t.Helper()
	for idx := range rows {
		if rows[idx].Name == name {
			return rows[idx]
		}
	}
	t.Fatalf("no row for %q in %+v", name, rows)
	return board.Row{}
}

func TestTheBoardTellsWhereEachSessionStands(t *testing.T) {
	built := newRig(
		t,
		state.Session{Name: "asking"}, state.Session{Name: "busy"}, state.Session{Name: "put-away", Archived: true},
		state.Session{Name: "done"}, state.Session{Name: "quiet"},
	)
	built.said(t, "done", transcripts.Entry{Ts: firstReplyTs, Role: "assistant", Text: "voilà", Cost: 0.5})
	seenBefore, err := time.Parse(time.RFC3339, "2026-12-16T08:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	rows := built.board(boardOf{working: "busy", waiting: map[string]bool{"asking": true}, seenAt: seenBefore}).Rows(t.Context())
	for name, want := range map[string]board.State{
		"asking": board.Waiting, "busy": board.Working, "put-away": board.Archived, "done": board.Review, "quiet": board.Idle,
	} {
		if got := rowOf(t, rows, name).State; got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	done := rowOf(t, rows, "done")
	if done.Incomplete || done.Cost == nil || *done.Cost != 0.5 || done.LastText != "voilà" || done.LastTs != firstReplyTs || done.LastDoneTs != firstReplyTs {
		t.Fatalf("done = %+v, want its cost and its last answer", done)
	}
}

func TestTheBoardCarriesTheIdentityOfEachSession(t *testing.T) {
	built := newRig(
		t,
		state.Session{Name: "alpha", Title: "Refacto auth", Vendor: "banyan", Worktree: "/wt/alpha", Account: "work"},
		state.Session{Name: "beta", Worktree: "/srv/beta", Host: "box", Account: "home"},
	)
	built.branches.branch = "session/alpha"
	rows := built.board(boardOf{}).Rows(t.Context())
	alpha := rowOf(t, rows, "alpha")
	if alpha.Title != "Refacto auth" || alpha.Vendor != "banyan" || alpha.Host != "" || alpha.Branch != "session/alpha" || alpha.Account != "work" {
		t.Fatalf("alpha = %+v, want its title, vendor, branch and account", alpha)
	}
	if beta := rowOf(t, rows, "beta"); beta.Title != "" || beta.Host != "box" || beta.Branch != "" || beta.Account != "home" {
		t.Fatalf("beta = %+v, want its host, its account and no local branch", beta)
	}
}

func TestASessionReadTooLateIsUnknownWithoutPartialFigures(t *testing.T) {
	built := newRig(t, state.Session{Name: "lead"})
	writeReplies(t, built.journal("lead"), 1000)
	cold := rowOf(t, built.board(boardOf{}).Rows(cancelled(t)), "lead")
	if cold.State != board.Unknown || !cold.Incomplete {
		t.Fatalf("lead = %+v, want an unknown state flagged incomplete", cold)
	}
	if cold.Cost != nil || cold.LastTs != "" || cold.LastDoneTs != "" || cold.LastText != "" {
		t.Fatalf("lead carries figures of a transcript that was not read: %+v", cold)
	}
	if live := rowOf(t, built.board(boardOf{}).Rows(t.Context()), "lead"); live.State != board.Review || live.Incomplete || live.Cost == nil {
		t.Fatalf("lead read in time = %+v, want a complete review", live)
	}
}
