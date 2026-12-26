package budget

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

func TestAChangeLeavesTheCapsItDoesNotName(t *testing.T) {
	w := newWorld(Session{Name: "alpha", Caps: Caps{Cost: 5, Tokens: 1000, CohortCost: 10, CohortTokens: 2000}})
	if err := w.budget().Set("alpha", Change{Tokens: new(uint64(3000)), CohortCost: new(0.0)}); err != nil {
		t.Fatal(err)
	}
	want := Caps{Cost: 5, Tokens: 3000, CohortTokens: 2000}
	if got := w.sessions["alpha"].Caps; got != want {
		t.Fatalf("caps = %+v, want %+v", got, want)
	}
}

func TestAPauseEndsOnceItsCapNoLongerHolds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		caps   Caps
		paused pause.Reason
		change Change
		want   pause.Reason
	}{
		{"the cap is raised above the spending", Caps{Cost: 5}, pause.Cost, Change{Cost: new(20.0)}, 0},
		{"the cap is raised below the spending", Caps{Cost: 5}, pause.Cost, Change{Cost: new(5.5)}, pause.Cost},
		{"the cap is lifted", Caps{Cost: 5}, pause.Cost, Change{Cost: new(0.0)}, 0},
		{"the token cap is raised", Caps{Tokens: 1000}, pause.Tokens, Change{Tokens: new(uint64(5000))}, 0},
		{"the cost of the tree is raised", Caps{CohortCost: 6}, pause.CohortCost, Change{CohortCost: new(9.0)}, 0},
		{"the cost of the tree is raised too little", Caps{CohortCost: 6}, pause.CohortCost, Change{CohortCost: new(7.0)}, pause.CohortCost},
		{"the tokens of the tree are raised", Caps{CohortTokens: 1000}, pause.CohortTokens, Change{CohortTokens: new(uint64(9000))}, 0},
		{"another cap changes", Caps{Cost: 5}, pause.Cost, Change{Tokens: new(uint64(9000))}, pause.Cost},
		{"the pause has nothing to do with a cap", Caps{Cost: 5}, pause.WorkdirGone, Change{Cost: new(20.0)}, pause.WorkdirGone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(Session{Name: "alpha", Caps: tc.caps, Paused: tc.paused}, Session{Name: "child", Parent: "alpha"})
			w.spent = map[string]Spent{"alpha": {Cost: 6, Tokens: 1500}, "child": {Cost: 2, Tokens: 500}}
			if err := w.budget().Set("alpha", tc.change); err != nil {
				t.Fatal(err)
			}
			requirePaused(t, w, "alpha", tc.want)
			if !slices.Equal(w.resumed, []string{"alpha"}) {
				t.Fatalf("resumed %v, want alpha", w.resumed)
			}
		})
	}
}

func TestAWholeTreeTakesTheSameChange(t *testing.T) {
	w := newWorld(Session{Name: "lead", Caps: Caps{Tokens: 10}}, Session{Name: "child", Parent: "lead"})
	changed, err := w.budget().SetCohort("child", Change{Cost: new(4.0)})
	if err != nil || changed != 2 {
		t.Fatalf("changed %d, err = %v, want both sessions", changed, err)
	}
	if got := w.sessions["lead"].Caps; got != (Caps{Cost: 4, Tokens: 10}) {
		t.Fatalf("caps of the parent = %+v, want the cost set and the tokens kept", got)
	}
	if got := w.sessions["child"].Caps; got != (Caps{Cost: 4}) {
		t.Fatalf("caps of the child = %+v, want the cost set", got)
	}
	if !slices.Equal(w.resumed, []string{"lead", "child"}) {
		t.Fatalf("resumed %v, want both sessions", w.resumed)
	}
}

func TestAChangeOnAnUnknownSessionIsRefused(t *testing.T) {
	budget := newWorld().budget()
	_, cohortErr := budget.SetCohort("ghost", Change{})
	for _, err := range []error{budget.Set("ghost", Change{}), cohortErr} {
		if missing, found := errors.AsType[*roster.NotFoundError](err); !found || missing.Name != "ghost" {
			t.Errorf("err = %v, want ghost not found", err)
		}
	}
}

func TestAChangeThatCannotBeRecordedWakesNothing(t *testing.T) {
	w := newWorld(Session{Name: "lead"}, Session{Name: "child", Parent: "lead"})
	w.refuses = "child"
	changed, err := w.budget().SetCohort("lead", Change{Cost: new(4.0)})
	unsaved, found := errors.AsType[*SaveError](err)
	if !found || unsaved.Session != "child" || !errors.Is(err, errDisk) || changed != 0 {
		t.Fatalf("changed %d, err = %v, want the failure of the child", changed, err)
	}
	if !slices.Equal(w.resumed, []string{"lead"}) {
		t.Fatalf("resumed %v, want the recorded session alone", w.resumed)
	}
}

func TestASessionNeverGoesAboveItsParent(t *testing.T) {
	parent := Session{Name: "lead", Caps: Caps{Cost: 5, Tokens: 1000, CohortCost: 8, CohortTokens: 4000}}
	for _, tc := range []struct {
		name   string
		target string
		change Change
		above  Cap
		cap    float64
	}{
		{"below the parent", "worker", Change{Cost: new(4.0)}, "", 0},
		{"at the parent", "worker", Change{Cost: new(5.0)}, "", 0},
		{"above its cost", "worker", Change{Cost: new(6.0)}, CostCap, 5},
		{"a lifted cap", "worker", Change{Cost: new(0.0)}, CostCap, 5},
		{"above its tokens", "worker", Change{Tokens: new(uint64(2000))}, TokenCap, 1000},
		{"above the cost of its tree", "worker", Change{CohortCost: new(9.0)}, CohortCostCap, 8},
		{"above the tokens of its tree", "worker", Change{CohortTokens: new(uint64(5000))}, CohortTokenCap, 4000},
		{"nothing asked", "worker", Change{}, "", 0},
		{"without a parent", "free", Change{Cost: new(100.0)}, "", 0},
		{"whose parent is gone", "orphan", Change{Cost: new(100.0)}, "", 0},
		{"that does not exist", "ghost", Change{Cost: new(100.0)}, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(parent, Session{Name: "worker", Parent: "lead"}, Session{Name: "free"}, Session{Name: "orphan", Parent: "gone"})
			err := w.budget().WithinParent(tc.target, tc.change)
			if tc.above == "" {
				if err != nil {
					t.Fatalf("err = %v, want the change allowed", err)
				}
				return
			}
			refused, found := errors.AsType[*AboveParentError](err)
			if !found || *refused != (AboveParentError{Session: "worker", Parent: "lead", Cap: tc.above, Ceiling: tc.cap}) {
				t.Fatalf("err = %v, want %s refused above %v", err, tc.above, tc.cap)
			}
		})
	}
}

func TestAnUncappedParentHoldsNoChild(t *testing.T) {
	w := newWorld(Session{Name: "lead"}, Session{Name: "worker", Parent: "lead"})
	if err := w.budget().WithinParent("worker", Change{Cost: new(100.0), Tokens: new(uint64(0))}); err != nil {
		t.Fatalf("err = %v, want the change allowed", err)
	}
}
