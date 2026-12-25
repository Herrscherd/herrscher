package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestOneShotTapsRecordNothingOnceTheSeedHasReturned(t *testing.T) {
	var recorded []string
	runtime := oneShotSeedRuntime{
		asked:       seedDesk(t),
		persists:    newPersistWrites(),
		messages:    clitext.NewMessages(),
		publish:     func(string, contracts.Event) { recorded = append(recorded, "publish") },
		record:      func(string, state.TranscriptEntry) error { recorded = append(recorded, "transcript"); return nil },
		recordUsage: func(context.Context, state.Session, []usage.Record) { recorded = append(recorded, "usage") },
	}
	driver := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites()})
	gate := attachOneShotTaps(driver, state.Session{Person: authz.LocalPersonID, Name: "seed-a"}, runtime)

	driver.emitTap(contracts.Event{T: eventwire.EventReply})
	obs.LogCleanup(driver.sink.Transcript(state.TranscriptEntry{}))
	driver.sink.Usage(t.Context(), []usage.Record{{In: 1}})
	if want := []string{"publish", "transcript", "usage"}; !slices.Equal(recorded, want) {
		t.Fatalf("while the seed runs the taps recorded %v, want %v", recorded, want)
	}

	gate.shut()
	driver.emitTap(contracts.Event{T: eventwire.EventReply})
	obs.LogCleanup(driver.sink.Transcript(state.TranscriptEntry{}))
	driver.sink.Usage(t.Context(), []usage.Record{{In: 1}})
	if want := []string{"publish", "transcript", "usage"}; !slices.Equal(recorded, want) {
		t.Fatalf("after the seed returned the taps recorded %v, want nothing more than %v", recorded, want)
	}
}
