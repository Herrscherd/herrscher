package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestBudgetReason(t *testing.T) {
	cases := []struct {
		name           string
		sc             float64
		st             uint64
		cc, ctk        float64
		tkCap          uint64
		coc, coctk     float64
		cohortCost     float64
		cohortTokens   uint64
		cohortCostCap  float64
		cohortTokenCap uint64
		want           state.PauseReason
	}{
		{name: "under all caps", sc: 1, st: 100, cc: 5, tkCap: 1000, want: 0},
		{name: "cost cap tripped", sc: 6, st: 100, cc: 5, tkCap: 1000, want: state.PausedCost},
		{name: "token cap tripped", sc: 1, st: 2000, cc: 5, tkCap: 1000, want: state.PausedTokens},
		{name: "uncapped never trips", sc: 999, st: 999999, want: 0},
		{name: "cohort cost tripped", sc: 1, st: 10, cohortCost: 12, cohortCostCap: 10, want: state.PausedCohortCost},
		{name: "cohort tokens tripped", sc: 1, st: 10, cohortTokens: 5000, cohortTokenCap: 4000, want: state.PausedCohortTokens},
		{name: "session wins over cohort", sc: 6, cc: 5, cohortCost: 12, cohortCostCap: 10, want: state.PausedCost},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := budgetReason(tc.sc, tc.st, tc.cc, tc.tkCap,
				tc.cohortCost, tc.cohortTokens, tc.cohortCostCap, tc.cohortTokenCap)
			if got != tc.want {
				t.Fatalf("budgetReason = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSessionBudgetGate_CheckTrips(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "game", CostCap: 5}}
	if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), "game"), state.TranscriptEntry{
		Ts: "2026-07-27T00:00:00Z", Role: "assistant", Text: "done", Cost: 6,
	}); err != nil {
		t.Fatal(err)
	}

	gate := h.BudgetGate()
	reason := gate.Check("game").Reason
	if reason != state.PausedCost {
		t.Fatalf("reason = %v, want %v", reason, state.PausedCost)
	}
	sess, ok := st.FindSession("game")
	if !ok || sess.PausedReason != state.PausedCost {
		t.Fatalf("PausedReason not persisted: ok=%v sess=%+v", ok, sess)
	}
}

func TestSessionBudgetGate_CheckHeadroom(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{
		{Name: "parent", TokenCap: 1000, CohortTokenCap: 1200},
		{Name: "child", Parent: "parent", TokenCap: 1000, CohortTokenCap: 1200},
		{Name: "free"},
	}
	for _, s := range []struct {
		name string
		in   int
		out  int
	}{{"parent", 200, 100}, {"child", 400, 100}} {
		if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), s.name), state.TranscriptEntry{
			Ts: "2026-08-04T00:00:00Z", Role: "assistant", Text: "done", TokensIn: s.in, TokensOut: s.out,
		}); err != nil {
			t.Fatal(err)
		}
	}

	gate := h.BudgetGate()

	child := gate.Check("child")
	if !child.Capped || child.Headroom != 400 {
		t.Fatalf("Check(child) headroom = (%d, %v), want (400, true)", child.Headroom, child.Capped)
	}
	if free := gate.Check("free"); free.Capped || free.Headroom != 0 {
		t.Fatalf("Check(free) headroom = (%d, %v), want (0, false)", free.Headroom, free.Capped)
	}
	if ghost := gate.Check("ghost"); ghost.Capped || ghost.Headroom != 0 {
		t.Fatalf("Check of an unknown session = (%d, %v), want (0, false)", ghost.Headroom, ghost.Capped)
	}
}

func TestSessionBudgetGate_HeadroomFloorsAtZero(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "spent", TokenCap: 100}}
	if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), "spent"), state.TranscriptEntry{
		Ts: "2026-08-04T00:00:00Z", Role: "assistant", Text: "done", TokensIn: 500, TokensOut: 500,
	}); err != nil {
		t.Fatal(err)
	}
	spent := h.BudgetGate().Check("spent")
	if !spent.Capped || spent.Headroom != 0 {
		t.Fatalf("headroom over cap = (%d, %v), want (0, true)", spent.Headroom, spent.Capped)
	}
}

func TestSessionBudgetGate_UncappedNeverTrips(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "free"}}
	if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), "free"), state.TranscriptEntry{
		Ts: "2026-07-27T00:00:00Z", Role: "assistant", Text: "done", Cost: 999,
	}); err != nil {
		t.Fatal(err)
	}

	gate := h.BudgetGate()
	reason := gate.Check("free").Reason
	if reason != 0 {
		t.Fatalf("reason = %v, want empty", reason)
	}
	sess, ok := st.FindSession("free")
	if !ok || sess.PausedReason != 0 {
		t.Fatalf("PausedReason must stay empty: ok=%v sess=%+v", ok, sess)
	}
}

func TestNonNegativeCountClampsNegativeTotals(t *testing.T) {
	if got := nonNegativeCount(-3); got != 0 {
		t.Fatalf("nonNegativeCount(-3) = %d, want 0", got)
	}
	if got := nonNegativeCount(7); got != 7 {
		t.Fatalf("nonNegativeCount(7) = %d, want 7", got)
	}
}

func TestSessionSetBudgetReportsAnUnknownSession(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	_, err := h.sessionSetBudgetRun(context.Background(), args("name", "ghost", "cost-cap", "5"))
	if _, ok := errors.AsType[*SessionNotFoundError](err); !ok {
		t.Fatalf("err = %v, want a *SessionNotFoundError", err)
	}
}

func TestSessionBudgetGate_UncappedSessionLeavesTheSharedFoldUntouched(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "free"}}
	path := state.TranscriptPath(h.PartDir(), "free")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const before = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":1}` + "\n"
	const after = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":6}` + "\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	h.BudgetGate().Check("free")
	if err := os.WriteFile(path, []byte(after), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := h.Transcripts().Tally(path).Cost; got != 6 {
		t.Fatalf("Tally after an uncapped Check = %v, want 6: the gate folded the transcript it had no cap to check", got)
	}
}

func TestSessionBudgetGate_CheckReadsNoCohortMemberWithoutACohortCap(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "lead", CostCap: 5}, {Name: "kid", Parent: "lead"}}
	path := state.TranscriptPath(h.PartDir(), "kid")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const earlier = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":1}` + "\n"
	const rewritten = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":6}` + "\n"
	const closing = `{"ts":"2026-08-04T00:00:01Z","role":"user","text":"a closing turn long enough to fill the whole anchor window of the fold"}` + "\n"
	if err := os.WriteFile(path, []byte(earlier+closing), 0o600); err != nil {
		t.Fatal(err)
	}

	h.BudgetGate().Check("lead")
	if err := os.WriteFile(path, []byte(rewritten+closing), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := h.Transcripts().Tally(path).Cost; got != 6 {
		t.Fatalf("Tally after a Check with no cohort cap = %v, want 6: the gate read a cohort member it had no cohort cap to weigh", got)
	}
}

func TestSessionBudgetGate_SubscriptionTokensFollowTheSwitch(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.ConnectionMarks = []connection.Mark{{ID: "sub", Subscription: true}}
	st.Sessions = []state.Session{{Name: "game", Connection: "sub", TokenCap: 100}}
	if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), "game"), state.TranscriptEntry{
		Ts: "2026-08-04T00:00:00Z", Role: "assistant", Text: "done", TokensIn: 60, TokensOut: 40,
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{Subagents: true, Subscriptions: false}); err != nil {
		t.Fatal(err)
	}
	off := h.BudgetGate().Check("game")
	if off.Reason != 0 || off.Headroom != 100 || !off.Capped {
		t.Fatalf("switch off: check = %+v, want no reason, headroom 100, capped", off)
	}
	sess, _ := st.FindSession("game")
	if sess.PausedReason != 0 {
		t.Fatalf("switch off: PausedReason = %q, want none", sess.PausedReason)
	}

	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{Subagents: true, Subscriptions: true}); err != nil {
		t.Fatal(err)
	}
	if on := h.BudgetGate().Check("game"); on.Reason != state.PausedTokens {
		t.Fatalf("switch on: reason = %q, want tokens", on.Reason)
	}
}

func TestSessionBudgetGate_SubscriptionCohortTokensFollowTheSwitch(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.ConnectionMarks = []connection.Mark{{ID: "api"}, {ID: "sub", Subscription: true}}
	st.Sessions = []state.Session{
		{Name: "parent", Connection: "api", CohortTokenCap: 100},
		{Name: "child", Parent: "parent", Connection: "sub"},
	}
	for _, s := range []struct {
		name string
		in   int
	}{{"parent", 20}, {"child", 80}} {
		if err := state.AppendTranscript(quietLog(), state.TranscriptPath(h.PartDir(), s.name), state.TranscriptEntry{
			Ts: "2026-08-04T00:00:00Z", Role: "assistant", Text: "done", TokensIn: s.in,
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{Subagents: true, Subscriptions: false}); err != nil {
		t.Fatal(err)
	}
	off := h.BudgetGate().Check("parent")
	if off.Reason != 0 || off.Headroom != 80 {
		t.Fatalf("switch off: check = %+v, want no reason, cohort headroom 80", off)
	}

	if err := st.SetExecutionDefaults(approval.ExecutionDefaults{Subagents: true, Subscriptions: true}); err != nil {
		t.Fatal(err)
	}
	on := h.BudgetGate().Check("parent")
	if on.Reason != state.PausedCohortTokens || on.Headroom != 0 {
		t.Fatalf("switch on: check = %+v, want cohort_tokens with no headroom", on)
	}
}
