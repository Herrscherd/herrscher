package approval

import (
	"slices"
	"testing"
)

func TestCoversPinsEveryPairOfModes(t *testing.T) {
	wantWorkers := map[Mode][]Mode{
		ModeAsk:         {ModePlan, ModeStrict},
		ModeAcceptEdits: {ModeAsk, ModePlan, ModeStrict},
		ModePlan:        nil,
		ModeStrict:      nil,
		ModeSmart:       {ModeStrict},
		ModeAuto:        {ModeAsk, ModeAcceptEdits, ModePlan, ModeStrict, ModeSmart, ModeBypass},
		ModeBypass:      {ModeAsk, ModeAcceptEdits, ModePlan, ModeStrict, ModeSmart, ModeAuto},
	}
	for _, leader := range Modes() {
		for _, worker := range Modes() {
			want := leader == worker || slices.Contains(wantWorkers[leader], worker)
			if got := Covers(leader, worker); got != want {
				t.Errorf("Covers(%s, %s) = %v, want %v", leader, worker, got, want)
			}
		}
	}
}

func TestCoversRefusesSmartAndAcceptEditsBothWays(t *testing.T) {
	if Covers(ModeAcceptEdits, ModeSmart) {
		t.Error("accept-edits must not cover smart: smart may run a judged edit without a human")
	}
	if Covers(ModeSmart, ModeAcceptEdits) {
		t.Error("smart must not cover accept-edits: accept-edits lets an unmatched edit through without a judge")
	}
}

func TestCoversKeepsPlanAndStrictIncomparable(t *testing.T) {
	if Covers(ModePlan, ModeStrict) || Covers(ModeStrict, ModePlan) {
		t.Error("plan and strict must not cover each other")
	}
}
