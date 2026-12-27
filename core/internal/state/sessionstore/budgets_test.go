package sessionstore

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type spendRecorder struct {
	spent float64
	asked []bool
}

func (r *spendRecorder) spend(countSubscriptions bool) (float64, error) {
	r.asked = append(r.asked, countSubscriptions)
	return r.spent, nil
}

type budgetBox struct {
	store    *state.State
	journals string
	day      *spendRecorder
}

func newBudgetBox(t *testing.T, sessions ...state.Session) *budgetBox {
	t.Helper()
	dir := t.TempDir()
	st, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for idx := range sessions {
		if err := st.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	return &budgetBox{store: st, journals: dir, day: &spendRecorder{}}
}

func (b *budgetBox) budget() *budget.Budget {
	log := slog.New(slog.DiscardHandler)
	return budget.New(budget.Needs{
		Sessions: Budgets{Store: b.store, Writes: inflight.NewWrites(time.Second)},
		Ledger:   Spending{Store: b.store, Tallies: transcripts.NewCache(log), Journals: b.journals, Day: b.day.spend},
		Resume:   func(string) {},
		Log:      log,
	})
}

func (b *budgetBox) spends(t *testing.T, session string, cost float64, tokensIn, tokensOut int) {
	t.Helper()
	err := transcripts.Append(slog.New(slog.DiscardHandler), transcripts.Path(b.journals, session), transcripts.Entry{
		Ts: "2026-08-04T00:00:00Z", Role: "assistant", Text: "done", Cost: cost, TokensIn: tokensIn, TokensOut: tokensOut,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (b *budgetBox) countsSubscriptions(t *testing.T, counted bool, dayCost float64) {
	t.Helper()
	if err := b.store.SetExecutionDefaults(approval.ExecutionDefaults{DayCost: dayCost, Subagents: true, Subscriptions: counted}); err != nil {
		t.Fatal(err)
	}
}

func TestTheBudgetWeighsTheTranscriptsAndRecordsThePause(t *testing.T) {
	box := newBudgetBox(t, state.Session{Name: "lead", CohortTokenCap: 700}, state.Session{Name: "child", Parent: "lead", CostCap: 5, TokenCap: 1000})
	box.spends(t, "lead", 1, 200, 100)
	box.spends(t, "child", 6, 300, 200)
	budgets := box.budget()
	if got, want := budgets.Check("child"), (budget.Verdict{Reason: pause.Cost, Headroom: 500, Capped: true}); got != want {
		t.Fatalf("child = %+v, want %+v", got, want)
	}
	if got, want := budgets.Check("lead"), (budget.Verdict{Reason: pause.CohortTokens, Capped: true}); got != want {
		t.Fatalf("lead = %+v, want %+v", got, want)
	}
	for name, want := range map[string]pause.Reason{"child": pause.Cost, "lead": pause.CohortTokens} {
		if session, _ := box.store.FindSession(name); session.PausedReason != want {
			t.Errorf("recorded pause of %s = %v, want %v", name, session.PausedReason, want)
		}
	}
}

func TestSubscriptionTokensCountOnlyWhenSwitchedOn(t *testing.T) {
	box := newBudgetBox(t, state.Session{Name: "lead", Connection: "api", CohortTokenCap: 100}, state.Session{Name: "child", Parent: "lead", Connection: "sub", TokenCap: 80})
	box.store.ConnectionMarks = []connection.Mark{{ID: "api"}, {ID: "sub", Subscription: true}}
	box.spends(t, "lead", 0, 20, 0)
	box.spends(t, "child", 0, 60, 20)
	budgets := box.budget()

	box.countsSubscriptions(t, false, 0)
	if got, want := budgets.Check("child"), (budget.Verdict{Headroom: 80, Capped: true}); got != want {
		t.Errorf("switch off: child = %+v, want %+v", got, want)
	}
	if got, want := budgets.Check("lead"), (budget.Verdict{Headroom: 80, Capped: true}); got != want {
		t.Errorf("switch off: lead = %+v, want %+v", got, want)
	}

	box.countsSubscriptions(t, true, 0)
	if got, want := budgets.Check("child"), (budget.Verdict{Reason: pause.Tokens, Capped: true}); got != want {
		t.Errorf("switch on: child = %+v, want %+v", got, want)
	}
	if got, want := budgets.Check("lead"), (budget.Verdict{Reason: pause.CohortTokens, Capped: true}); got != want {
		t.Errorf("switch on: lead = %+v, want %+v", got, want)
	}
}

func TestTheDayCapFollowsTheSubscriptionSwitch(t *testing.T) {
	box := newBudgetBox(t, state.Session{Name: "alpha"})
	box.day.spent = 10
	for _, counted := range []bool{false, true} {
		box.countsSubscriptions(t, counted, 10)
		if got := box.budget().Check("alpha").Reason; got != pause.DayCost {
			t.Fatalf("reason = %v, want %v", got, pause.DayCost)
		}
	}
	if len(box.day.asked) != 2 || box.day.asked[0] || !box.day.asked[1] {
		t.Fatalf("the day was asked with %v, want the switch each time", box.day.asked)
	}
}

func TestANewCapIsRecordedWithThePauseItEnds(t *testing.T) {
	box := newBudgetBox(t, state.Session{Name: "alpha", CostCap: 5, TokenCap: 1000, PausedReason: pause.Cost})
	box.spends(t, "alpha", 6, 10, 0)
	if err := box.budget().Set("alpha", budget.Change{Cost: new(20.0), CohortCost: new(30.0), CohortTokens: new(uint64(9000))}); err != nil {
		t.Fatal(err)
	}
	got, _ := box.store.FindSession("alpha")
	if got.CostCap != 20 || got.TokenCap != 1000 || got.CohortCostCap != 30 || got.CohortTokenCap != 9000 || got.PausedReason != 0 {
		t.Fatalf("recorded %+v, want the new caps, the kept one and no pause", got)
	}
}
