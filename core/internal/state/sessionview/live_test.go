package sessionview_test

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func TestTheHostTheBranchAndTheAccountOfEachSessionAreCarried(t *testing.T) {
	built := newRig(
		t,
		state.Session{Name: "alpha", Worktree: "/wt/alpha", Account: "work"},
		state.Session{Name: "beta", Worktree: "/srv/beta", Host: "box", Account: "home"},
	)
	built.branches.branch = "session/alpha"
	rows := built.listed(t)
	if alpha := rows[0]; alpha["host"] != "" || alpha["branch"] != "session/alpha" || alpha["account"] != "work" {
		t.Fatalf("alpha row = %v, want an empty host, branch session/alpha, account work", alpha)
	}
	if beta := rows[1]; beta["host"] != "box" || beta["branch"] != "" || beta["account"] != "home" {
		t.Fatalf("beta row = %v, want host box, no local branch, account home", beta)
	}
}

func TestOnlyDetailedRowsReadTheBranch(t *testing.T) {
	built := newRig(t, state.Session{Name: "alpha", Worktree: "/wt/alpha"})
	view := built.view()
	view.Rows()
	view.Entries()
	if built.branches.reads != 0 {
		t.Fatalf("the recorded rows read the branch %d times, want 0", built.branches.reads)
	}
	view.DetailedRows(t.Context())
	if built.branches.reads == 0 {
		t.Fatal("the detailed rows never read the branch")
	}
}

func TestDetailedRowsGiveUpBranchReadsWithinTheirBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sessions []state.Session
		for idx := range 4 {
			name := fmt.Sprintf("s%d", idx)
			sessions = append(sessions, state.Session{Name: name, Worktree: "/wt/" + name})
		}
		built := newRig(t, sessions...)
		built.branches.hang = true
		start := time.Now()
		if rows := built.view().DetailedRows(t.Context()); len(rows) != len(sessions) {
			t.Fatalf("%d rows, want %d", len(rows), len(sessions))
		}
		if elapsed := time.Since(start); elapsed > worktree.SessionsBranchBudget {
			t.Fatalf("the rows took %s, want their branch reads bounded by %s", elapsed, worktree.SessionsBranchBudget)
		}
	})
}

func TestARunningTurnIsCarriedWithItsStartAndItsActivity(t *testing.T) {
	built := newRig(t, state.Session{Name: "game"}, state.Session{Name: "idle"})
	built.turns = fakeTurns{
		started:    map[string]time.Time{"game": time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)},
		activities: map[string]string{"game": "je lis le dépôt"},
	}
	rows := built.listed(t)
	if rows[0]["turnStartedAt"] != "2026-12-21T09:30:00Z" || rows[0]["activity"] != "je lis le dépôt" {
		t.Fatalf("row of a running turn = %v, want its start as a UTC instant and its activity", rows[0])
	}
	requireAbsent(t, rows[1], "turnStartedAt")
	requireAbsent(t, rows[1], "activity")
}

func TestADetailedRowCarriesTheStartOfARunningTurn(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	built := newRig(t, state.Session{Name: "game"})
	built.turns.started = map[string]time.Time{"game": at}
	row, _ := built.view().DetailedRow(t.Context(), "game")
	if row.TurnStartedAt == nil || !row.TurnStartedAt.Equal(at) {
		t.Fatalf("turn started at %v, want %v", row.TurnStartedAt, at)
	}
}

func TestOnlyACoordinatedSessionCarriesItsCoordination(t *testing.T) {
	built := newRig(t, state.Session{Name: "lead1"}, state.Session{Name: "solo1"})
	built.coordination = map[string]coordination.View{"lead1": {Role: "lead", Lead: "lead1", Reported: 2, Expected: 3}}
	rows := built.listed(t)
	coordinated := objectIn(t, rows[0], "coordination")
	if coordinated["role"] != "lead" || coordinated["reported"] != 2.0 || coordinated["expected"] != 3.0 {
		t.Fatalf("coordination = %v, want a lead with 2 of 3 reports", coordinated)
	}
	requireAbsent(t, rows[1], "coordination")
}
