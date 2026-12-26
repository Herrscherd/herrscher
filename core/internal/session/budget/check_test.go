package budget

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestASessionStopsAtTheFirstCapItReaches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		caps  Caps
		own   Spent
		child Spent
		want  pause.Reason
	}{
		{"under all its caps", Caps{Cost: 5, Tokens: 1000}, Spent{1, 100}, Spent{}, 0},
		{"over its cost", Caps{Cost: 5, Tokens: 1000}, Spent{6, 100}, Spent{}, pause.Cost},
		{"at its cost", Caps{Cost: 5}, Spent{5, 100}, Spent{}, pause.Cost},
		{"over its tokens", Caps{Cost: 5, Tokens: 1000}, Spent{1, 2000}, Spent{}, pause.Tokens},
		{"at its tokens", Caps{Tokens: 1000}, Spent{1, 1000}, Spent{}, pause.Tokens},
		{"without a cap", Caps{}, Spent{999, 999999}, Spent{}, 0},
		{"over the cost of its tree", Caps{CohortCost: 10}, Spent{1, 10}, Spent{11, 0}, pause.CohortCost},
		{"over the tokens of its tree", Caps{CohortTokens: 4000}, Spent{1, 10}, Spent{0, 4990}, pause.CohortTokens},
		{"over its cost and the one of its tree", Caps{Cost: 5, CohortCost: 10}, Spent{6, 0}, Spent{6, 0}, pause.Cost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(Session{Name: "lead", Caps: tc.caps}, Session{Name: "child", Parent: "lead"})
			w.spent = map[string]Spent{"lead": tc.own, "child": tc.child}
			if got := w.budget().Check("lead").Reason; got != tc.want {
				t.Fatalf("reason = %v, want %v", got, tc.want)
			}
			requirePaused(t, w, "lead", tc.want)
		})
	}
}

func TestTheHeadroomIsWhatTheTightestTokenCapLeaves(t *testing.T) {
	caps := Caps{Tokens: 1000, CohortTokens: 1200}
	for _, tc := range []struct {
		name string
		caps Caps
		want Verdict
	}{
		{"both caps", caps, Verdict{Headroom: 400, Capped: true}},
		{"its own cap", Caps{Tokens: 1000}, Verdict{Headroom: 500, Capped: true}},
		{"a cost cap alone", Caps{Cost: 10}, Verdict{}},
		{"no cap", Caps{}, Verdict{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(Session{Name: "lead"}, Session{Name: "child", Parent: "lead", Caps: tc.caps})
			w.spent = map[string]Spent{"lead": {Tokens: 300}, "child": {Tokens: 500}}
			if got := w.budget().Check("child"); got != tc.want {
				t.Fatalf("verdict = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestTheHeadroomStopsAtZero(t *testing.T) {
	w := newWorld(Session{Name: "alpha", Caps: Caps{Tokens: 100}})
	w.spent["alpha"] = Spent{Tokens: 1000}
	want := Verdict{Reason: pause.Tokens, Capped: true}
	if got := w.budget().Check("alpha"); got != want {
		t.Fatalf("verdict = %+v, want %+v", got, want)
	}
}

func TestAnUnknownSessionIsNotHeld(t *testing.T) {
	if got := newWorld().budget().Check("ghost"); got != (Verdict{}) {
		t.Fatalf("verdict = %+v, want none", got)
	}
}

func TestOnlyWhatACapNeedsIsWeighed(t *testing.T) {
	for _, tc := range []struct {
		name string
		caps Caps
		want []string
	}{
		{"nothing without a cap", Caps{}, nil},
		{"the session alone without a cap on its tree", Caps{Cost: 5}, []string{"lead"}},
		{"the whole tree with one", Caps{CohortCost: 5}, []string{"lead", "lead", "child"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(Session{Name: "lead", Caps: tc.caps}, Session{Name: "child", Parent: "lead"})
			w.budget().Check("lead")
			if !slices.Equal(w.weighed, tc.want) {
				t.Fatalf("weighed %v, want %v", w.weighed, tc.want)
			}
		})
	}
}

func TestAPauseThatCannotBeRecordedStillHolds(t *testing.T) {
	w := newWorld(Session{Name: "alpha", Caps: Caps{Cost: 5}})
	w.spent["alpha"] = Spent{Cost: 6}
	w.refuses = "alpha"
	if got := w.budget().Check("alpha").Reason; got != pause.Cost {
		t.Fatalf("reason = %v, want %v", got, pause.Cost)
	}
}

func TestTheDayCapHoldsEverySessionOnceReached(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spent float64
		err   error
		want  pause.Reason
	}{
		{"below", 9.99, nil, 0},
		{"at", 10, nil, pause.DayCost},
		{"above on a partial ledger", 12, errors.New("partial"), pause.DayCost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(Session{Name: "alpha"})
			w.dayCap, w.daySpent, w.dayErr = 10, tc.spent, tc.err
			if got := w.budget().Check("alpha").Reason; got != tc.want {
				t.Fatalf("reason = %v, want %v", got, tc.want)
			}
			requirePaused(t, w, "alpha", 0)
		})
	}
}

func TestTheDayIsReadOnlyWhenItCanDecide(t *testing.T) {
	uncapped := newWorld(Session{Name: "alpha"})
	uncapped.daySpent = 1e9
	if got := uncapped.budget().Check("alpha").Reason; got != 0 || uncapped.dayReads != 0 {
		t.Fatalf("without a day cap: reason %v after %d reads, want neither", got, uncapped.dayReads)
	}
	held := newWorld(Session{Name: "alpha", Caps: Caps{Cost: 5}})
	held.spent["alpha"] = Spent{Cost: 6}
	held.dayCap, held.daySpent = 10, 100
	if got := held.budget().Check("alpha").Reason; got != pause.Cost || held.dayReads != 0 {
		t.Fatalf("already held: reason %v after %d reads, want its own cap without a read", got, held.dayReads)
	}
}
