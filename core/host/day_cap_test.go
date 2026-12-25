package host

import (
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type reasonGate struct {
	reason pause.Reason
}

func (g reasonGate) Check(string) manager.BudgetCheck {
	return manager.BudgetCheck{Reason: g.reason}
}

type spendRecorder struct {
	spent float64
	err   error
	asked []bool
}

func (r *spendRecorder) spend(countSubscriptions bool) (float64, error) {
	r.asked = append(r.asked, countSubscriptions)
	return r.spent, r.err
}

func dayGateWith(t *testing.T, defaults approval.ExecutionDefaults, inner budgetGate, spend *spendRecorder) dayCapGate {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExecutionDefaults(defaults); err != nil {
		t.Fatal(err)
	}
	return dayCapGate{inner: inner, state: st, spend: spend.spend, log: slog.New(slog.DiscardHandler)}
}

func TestDayCapTripsAtTheCapNotBelow(t *testing.T) {
	defaults := approval.ExecutionDefaults{DayCost: 10, Subagents: true, Subscriptions: true}
	at := &spendRecorder{spent: 10}
	if got := dayGateWith(t, defaults, reasonGate{}, at).Check("s").Reason; got != pause.DayCost {
		t.Fatalf("spend at the cap: reason %v, want %v", got, pause.DayCost)
	}
	below := &spendRecorder{spent: 9.99}
	if got := dayGateWith(t, defaults, reasonGate{}, below).Check("s").Reason; got != 0 {
		t.Fatalf("spend below the cap: reason %v, want none", got)
	}
}

func TestZeroDayCapNeverTrips(t *testing.T) {
	spend := &spendRecorder{spent: 1e9}
	gate := dayGateWith(t, approval.ExecutionDefaults{Subagents: true, Subscriptions: true}, reasonGate{}, spend)
	if got := gate.Check("s").Reason; got != 0 {
		t.Fatalf("no day cap: reason %v, want none", got)
	}
	if len(spend.asked) != 0 {
		t.Fatalf("no day cap still read the ledger %d times", len(spend.asked))
	}
}

func TestInnerReasonWinsOverTheDayCap(t *testing.T) {
	spend := &spendRecorder{spent: 100}
	gate := dayGateWith(t, approval.ExecutionDefaults{DayCost: 10, Subagents: true, Subscriptions: true}, reasonGate{reason: pause.Cost}, spend)
	if got := gate.Check("s").Reason; got != pause.Cost {
		t.Fatalf("inner reason: got %v, want cost", got)
	}
	if len(spend.asked) != 0 {
		t.Fatal("a session already capped still read the ledger")
	}
}

func TestDayCapPassesTheSubscriptionSwitch(t *testing.T) {
	spend := &spendRecorder{spent: 0}
	dayGateWith(t, approval.ExecutionDefaults{DayCost: 10, Subagents: true, Subscriptions: false}, reasonGate{}, spend).Check("s")
	if len(spend.asked) != 1 || spend.asked[0] {
		t.Fatalf("subscriptions off: spend asked with %v, want [false]", spend.asked)
	}
}

func TestDayCapStillEnforcesOnAPartialLedger(t *testing.T) {
	spend := &spendRecorder{spent: 12, err: errors.New("partial")}
	if got := dayGateWith(t, approval.ExecutionDefaults{DayCost: 10, Subagents: true, Subscriptions: true}, reasonGate{}, spend).Check("s").Reason; got != pause.DayCost {
		t.Fatalf("partial ledger: reason %v, want %v", got, pause.DayCost)
	}
}
