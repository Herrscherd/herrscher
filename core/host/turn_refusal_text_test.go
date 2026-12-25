package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestRefusedTurnReadsTheSentenceOfItsRefusal(t *testing.T) {
	messages := clitext.NewMessages()
	costParams := clitext.Params{clitext.ParamReason: messages.For(i18n.English).Text(pauseReasonLabel(pause.Cost), nil)}
	heldSeed := seedItem("task", "turn")
	heldSeed.parkID = "kept"
	for name, refusal := range map[string]struct {
		item   queued
		reason pause.Reason
		key    clitext.Key
		params clitext.Params
		kept   bool
	}{
		"kept until the cost cap is raised": {inputItem("hello"), pause.Cost, clitext.TurnBudgetRefusedParked, costParams, true},
		"kept until the day cap frees":      {inputItem("hello"), pause.DayCost, clitext.TurnBudgetRefusedParkedDay, nil, true},
		"not kept":                          {seedItem("task", "turn"), pause.Cost, clitext.TurnBudgetRefused, costParams, false},
		"kept entry that stays stored":      {heldSeed, pause.Cost, clitext.TurnParkStoreFailed, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
			d, _ := recordedParkingDriver(st, &lockedGate{reason: refusal.reason})
			d.parked = parkedturns.New(d.name, &dropFailingStore{State: st, fail: true})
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
