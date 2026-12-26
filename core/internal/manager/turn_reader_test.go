package manager

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeTurns struct {
	started  map[string]time.Time
	resumed  []string
	activity string
}

func (f *fakeTurns) TurnStartedAt(name string) (time.Time, bool) {
	at, ok := f.started[name]
	return at, ok
}

func (f *fakeTurns) ResumeParkedTurn(name string) {
	f.resumed = append(f.resumed, name)
}

func (f *fakeTurns) ActivityOf(name string) (string, bool) {
	return f.activity, f.activity != ""
}

func TestStampTurnExposesTheStartOfARunningTurn(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	h := &Handler{}
	h.SetTurnReader(&fakeTurns{started: map[string]time.Time{"game": at}})
	row := protocol.SessionRow{Name: "game"}
	h.stampTurn(&row, "game")
	if row.TurnStartedAt == nil || !row.TurnStartedAt.Equal(at) {
		t.Fatalf("TurnStartedAt = %v, want %v", row.TurnStartedAt, at)
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"turnStartedAt":"2026-12-21T09:30:00Z"`) {
		t.Fatalf("json = %s, want the start as a UTC instant", b)
	}
}

func TestStampTurnOmitsAnIdleSession(t *testing.T) {
	h := &Handler{}
	h.SetTurnReader(&fakeTurns{})
	row := protocol.SessionRow{Name: "game"}
	h.stampTurn(&row, "game")
	if row.TurnStartedAt != nil {
		t.Fatalf("TurnStartedAt = %v, want absent for an idle session", row.TurnStartedAt)
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "turnStartedAt") {
		t.Fatalf("json = %s, want no turnStartedAt key", b)
	}
}

func TestStampTurnWithoutReaderLeavesTheRowAlone(t *testing.T) {
	h := &Handler{}
	row := protocol.SessionRow{Name: "game"}
	h.stampTurn(&row, "game")
	if row.TurnStartedAt != nil {
		t.Fatalf("TurnStartedAt = %v, want none without a reader", row.TurnStartedAt)
	}
}

func TestSetBudgetAsksForTheParkedTurnResume(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "game", CostCap: 5, PausedReason: pause.Cost}}
	turns := &fakeTurns{}
	h.SetTurnReader(turns)
	if _, err := h.sessionSetBudgetRun(context.Background(), args("name", "game", "cost-cap", "20")); err != nil {
		t.Fatal(err)
	}
	if len(turns.resumed) != 1 || turns.resumed[0] != "game" {
		t.Fatalf("resumed = %v, want [game] once the cap is raised", turns.resumed)
	}
}

func TestSetBudgetAsksForTheParkedTurnResumeOnTokenCap(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "game", TokenCap: 1000, PausedReason: pause.Tokens}}
	turns := &fakeTurns{}
	h.SetTurnReader(turns)
	if _, err := h.sessionSetBudgetRun(context.Background(), args("name", "game", "token-cap", "5000")); err != nil {
		t.Fatal(err)
	}
	if len(turns.resumed) != 1 || turns.resumed[0] != "game" {
		t.Fatalf("resumed = %v, want [game] once the token cap is raised", turns.resumed)
	}
}

func TestSessionListAndWhoCarryTheStartOfARunningTurn(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "game", Agent: "agent"}}
	h.SetTurnReader(&fakeTurns{started: map[string]time.Time{"game": at}})

	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []protocol.SessionRow
	if err = json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("list not JSON: %v (%q)", err, out)
	}
	if len(rows) != 1 || rows[0].TurnStartedAt == nil || !rows[0].TurnStartedAt.Equal(at) {
		t.Fatalf("list rows = %+v, want the running turn's start", rows)
	}

	whoInput := args("name", "game")
	whoInput.JSON = true
	who, err := plainJSON(h.sessionWhoRun(context.Background(), whoInput))
	if err != nil {
		t.Fatal(err)
	}
	var row protocol.SessionRow
	if err = json.Unmarshal([]byte(who), &row); err != nil {
		t.Fatalf("who not JSON: %v (%q)", err, who)
	}
	if row.TurnStartedAt == nil || !row.TurnStartedAt.Equal(at) {
		t.Fatalf("who = %+v, want the running turn's start", row)
	}
}
