package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRefusedTurnReadsTheSentenceOfItsRefusal(t *testing.T) {
	messages := clitext.NewMessages()
	costParams := clitext.Params{clitext.ParamReason: messages.For(i18n.English).Text(pauseReasonLabel(state.PausedCost), nil)}
	heldSeed := seedItem("task", "turn")
	heldSeed.parkID = "kept"
	for name, refusal := range map[string]struct {
		item   queued
		reason state.PauseReason
		key    clitext.Key
		params clitext.Params
		kept   bool
	}{
		"kept until the cost cap is raised": {inputItem("hello"), state.PausedCost, clitext.TurnBudgetRefusedParked, costParams, true},
		"kept until the day cap frees":      {inputItem("hello"), state.PausedDayCost, clitext.TurnBudgetRefusedParkedDay, nil, true},
		"not kept":                          {seedItem("task", "turn"), state.PausedCost, clitext.TurnBudgetRefused, costParams, false},
		"kept entry that stays stored":      {heldSeed, state.PausedCost, clitext.TurnParkStoreFailed, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
			d, _ := recordedParkingDriver(st, &lockedGate{reason: refusal.reason})
			d.parkStore = &dropFailingStore{State: st, fail: true}
			want, err := messages.Text(i18n.English, refusal.key, refusal.params)
			if err != nil {
				t.Fatalf("the refusal has no sentence: %v", err)
			}
			got, kept := d.keepRefused(refusal.item, refusal.reason)
			if got != want || kept != refusal.kept {
				t.Fatalf("refusal = %q (kept %v), want %q (kept %v)", got, kept, want, refusal.kept)
			}
		})
	}
}
