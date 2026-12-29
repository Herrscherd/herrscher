package healthcheck

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
)

func noKey(string) *health.CompactionKey { return nil }

func TestAStageWithoutAReadableRunIsUnknownOnlyWhenTheRecordsArePartial(t *testing.T) {
	history := CompactionHistory{Partial: true, Last: map[string]health.Compaction{"oak": {Outcome: contracts.CompactDone}}}
	probes := compactionProbes([]string{"oak", "elm"}, history, noKey)
	if kept := probes[0].Check.Facts; !kept.CompactionPartial || kept.CompactionUnknown || kept.Compaction == nil {
		t.Errorf("facts of oak = %+v, want partial with its run kept, not unknown", kept)
	}
	if absent := probes[1].Check.Facts; !absent.CompactionPartial || !absent.CompactionUnknown || absent.Compaction != nil {
		t.Errorf("facts of elm = %+v, want partial and unknown, no run claimed", absent)
	}
	if whole := compactionProbes([]string{"elm"}, CompactionHistory{}, noKey)[0].Check.Facts; whole.CompactionPartial || whole.CompactionUnknown {
		t.Errorf("facts of elm = %+v, want a stage that never ran, not an unknown one", whole)
	}
}

func TestAStageTellsItsKeyItsLastSuccessAndItsLastFailure(t *testing.T) {
	failedAt := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	history := CompactionHistory{
		Succeeded: map[string]health.Compaction{"oak": {At: failedAt.Add(-time.Hour), Outcome: contracts.CompactDone}},
		Failed:    map[string]health.Compaction{"oak": {At: failedAt, Outcome: contracts.CompactFailed}},
	}
	absent := func(string) *health.CompactionKey { return &health.CompactionKey{Env: "PRUNER_API_KEY"} }
	facts := compactionProbes([]string{"oak"}, history, absent)[0].Check.Facts
	if facts.CompactionKey == nil || facts.CompactionKey.Present || facts.CompactionKey.Env != "PRUNER_API_KEY" {
		t.Errorf("key = %+v, want the variable named and absent", facts.CompactionKey)
	}
	if facts.CompactionSucceeded == nil || facts.CompactionSucceeded.Outcome != contracts.CompactDone {
		t.Errorf("succeeded = %+v, want the done run", facts.CompactionSucceeded)
	}
	if facts.CompactionFailed == nil || !facts.CompactionFailed.At.Equal(failedAt) {
		t.Errorf("failed = %+v, want the failed run", facts.CompactionFailed)
	}
}

func TestTheKeyOfAStageIsItsFirstRequiredVariable(t *testing.T) {
	registerOnly(
		t,
		plugin.Plugin{Manifest: contracts.Manifest{Kind: "oak", Category: contracts.CategoryCompactor, Config: []contracts.Setting{{Key: "country", Env: "COUNTRY"}, {Key: "key", Env: "HERRSCHER_TEST_PRUNER_KEY", Required: true}}}},
		plugin.Plugin{Manifest: contracts.Manifest{Kind: "elm", Category: contracts.CategoryCompactor, Config: []contracts.Setting{{Key: "country", Env: "COUNTRY"}}}},
	)
	if key := compactionKey("oak"); key == nil || key.Env != "HERRSCHER_TEST_PRUNER_KEY" || key.Present {
		t.Errorf("key of oak = %+v, want its required variable, absent", key)
	}
	t.Setenv("HERRSCHER_TEST_PRUNER_KEY", "set")
	if key := compactionKey("oak"); key == nil || !key.Present {
		t.Errorf("key of oak = %+v, want it present once set", key)
	}
	for _, name := range []string{"elm", "missing"} {
		if key := compactionKey(name); key != nil {
			t.Errorf("key of %s = %+v, want none", name, key)
		}
	}
}
