package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/usage"
)

type usageCapture struct {
	mu      sync.Mutex
	records []usage.Record
}

func (c *usageCapture) add(_ context.Context, records []usage.Record) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records = append(c.records, records...)
}

func (c *usageCapture) all() []usage.Record {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.records
}

func stageStats(stage string, outcome contracts.CompactOutcome) contracts.CompactStats {
	return contracts.CompactStats{
		Stage:         stage,
		Outcome:       outcome,
		Calls:         3,
		Kept:          1,
		Truncated:     1,
		Pruned:        1,
		CharsBefore:   1000,
		CharsAfter:    200,
		TokensRemoved: 300,
		Requests:      1,
		RequestTokens: 900,
		Duration:      time.Second,
	}
}

func recordedCompaction(stage string, outcome contracts.CompactOutcome) *usage.Compaction {
	return &usage.Compaction{
		Stage:         stage,
		Outcome:       outcome,
		Calls:         3,
		Kept:          1,
		Truncated:     1,
		Pruned:        1,
		CharsBefore:   1000,
		CharsAfter:    200,
		TokensRemoved: 300,
		Requests:      1,
		RequestTokens: 900,
		Duration:      time.Second,
	}
}

func recordedFailure(stage, note string) *usage.Compaction {
	entry := recordedCompaction(stage, contracts.CompactFailed)
	entry.Note = note
	return entry
}

func TestRecordCompactionKeepsOnlyValidStageStats(t *testing.T) {
	tests := []struct {
		name string
		runs []compaction.StageRun
		want []*usage.Compaction
	}{
		{name: "no stats records nothing"},
		{
			name: "a successful stage is recorded",
			runs: []compaction.StageRun{{Stats: stageStats("oak", contracts.CompactDone)}},
			want: []*usage.Compaction{recordedCompaction("oak", contracts.CompactDone)},
		},
		{
			name: "a failed stage is recorded with its outcome",
			runs: []compaction.StageRun{{Stats: stageStats("oak", contracts.CompactFailed), Note: "compaction.fell_back"}},
			want: []*usage.Compaction{recordedFailure("oak", "compaction.fell_back")},
		},
		{
			name: "a stage with an invalid outcome is left out, the others kept",
			runs: []compaction.StageRun{
				{Stats: stageStats("oak", 0)},
				{Stats: stageStats("backend", contracts.CompactShort)},
			},
			want: []*usage.Compaction{recordedCompaction("backend", contracts.CompactShort)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capture usageCapture
			d := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", sink: sessionSink{Usage: capture.add}})
			d.recordCompaction(t.Context(), tc.runs)
			assertRecorded(t, capture.all(), tc.want)
		})
	}
}

func assertRecorded(t *testing.T, records []usage.Record, want []*usage.Compaction) {
	t.Helper()
	if len(records) != len(want) {
		t.Fatalf("records = %+v, want %d", records, len(want))
	}
	for index := range records {
		if records[index].Session != "s1" || records[index].Time.IsZero() {
			t.Fatalf("record = %+v, want the session and the time of the run", records[index])
		}
		if !sameEntry(t, records[index].Compaction, want[index]) {
			t.Fatalf("compaction = %+v, want %+v", records[index].Compaction, want[index])
		}
	}
}

func sameEntry(t *testing.T, got, want *usage.Compaction) bool {
	t.Helper()
	if got == nil || got.Passage == "" {
		return false
	}
	withoutPassage := *got
	withoutPassage.Passage = ""
	return jsonOf(t, &withoutPassage) == jsonOf(t, want)
}

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %+v: %v", value, err)
	}
	return string(data)
}

func TestRecordCompactionWithoutUsageSinkDoesNotPanic(t *testing.T) {
	d := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1"})
	d.recordCompaction(t.Context(), []compaction.StageRun{{Stats: stageStats("oak", contracts.CompactDone)}})
}

func TestCompactionStatsReachTheUsageLedgerThroughTheBridge(t *testing.T) {
	var capture usageCapture
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(d *sessionDriver) {
		d.sink.Usage = capture.add
	})
	askCompaction(t, f.driver, "")
	nextFrame(t, f)
	stats := stageStats("backend", contracts.CompactShort)
	f.from <- mustAnswer(t, contracts.CompactResult{TokensAfter: 30_000, TokensMeasured: true, Note: "compacté", Stats: &stats})
	waitEmitted(t, f, eventwire.EventCompactionDone)
	records := capture.all()
	if len(records) != 1 || !sameEntry(t, records[0].Compaction, recordedCompaction("backend", contracts.CompactShort)) {
		t.Fatalf("records = %+v, want the bridge stage recorded as short", records)
	}
}

type measuredStage struct {
	stats *contracts.CompactStats
	err   error
}

func (s measuredStage) Compact(context.Context, contracts.CompactRequest, func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	return contracts.CompactResult{Stats: s.stats}, s.err
}

func TestCompactionStageOutcomeReachesTheUsageLedger(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		outcome contracts.CompactOutcome
		kind    string
		note    string
	}{
		{name: "a successful stage", outcome: contracts.CompactDone, kind: eventwire.EventCompactionDone},
		{name: "a failed stage", err: errors.New("boom"), outcome: contracts.CompactFailed, kind: eventwire.EventCompactionFailed, note: "compaction.unknown_failure"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capture usageCapture
			stats := stageStats("custom", tc.outcome)
			settings := withStage(compactSettings(92, "custom", contracts.CompactStageBackend), "custom", measuredStage{stats: &stats, err: tc.err})
			f := newConfiguredCompactFixture(t, backendfixture.Kind, policyOf(t, settings), func(d *sessionDriver) {
				d.sink.Usage = capture.add
			})
			askCompaction(t, f.driver, "")
			if tc.err == nil {
				nextFrame(t, f)
				f.from <- measuredAnswer(t, 30_000)
			}
			waitEmitted(t, f, tc.kind)
			records := capture.all()
			want := recordedCompaction("custom", tc.outcome)
			want.Note = tc.note
			if len(records) != 1 || !sameEntry(t, records[0].Compaction, want) {
				t.Fatalf("records = %s, want the custom stage recorded as %s", jsonOf(t, records), tc.outcome)
			}
		})
	}
}

func TestLastCompactionsReadsTheSevenDayWindow(t *testing.T) {
	now := time.Now().UTC()
	latest := now.Add(-time.Hour)
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now, Log: discardLogger()}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: now.Add(-2 * time.Hour), Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactDone}},
		{Time: latest, Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactFailed}},
		{Time: now.Add(-time.Minute), Session: "s1", Model: "opal", In: 5},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	history := lastCompactions(ledger)
	if history.Partial {
		t.Fatal("a readable ledger was read as partial")
	}
	got, ok := history.Last["oak"]
	if !ok || got.Outcome != contracts.CompactFailed || !got.At.Equal(latest) {
		t.Fatalf("last oak run = %+v, %t, want the failed run at %v", got, ok, latest)
	}
}

func TestLastCompactionsKeepsTheReadableDaysBesideATruncatedOne(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	ledger := usage.Ledger{Dir: dir, Now: time.Now, Log: discardLogger()}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: now, Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactDone}},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	oversized := filepath.Join(dir, now.AddDate(0, 0, -1).Format(time.DateOnly)+".jsonl")
	if err := os.WriteFile(oversized, nil, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.Truncate(oversized, 64<<20+1); err != nil {
		t.Fatalf("grow: %v", err)
	}
	history := lastCompactions(ledger)
	got, ok := history.Last["oak"]
	if !ok || got.Outcome != contracts.CompactDone {
		t.Fatalf("last oak run = %+v, %t, want the run of the readable day", got, ok)
	}
	if !history.Partial {
		t.Fatal("a skipped day was not told")
	}
}

func TestLastCompactionsKeepsTheRunOfADayBesideAHardReadFailure(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	ledger := usage.Ledger{Dir: dir, Now: time.Now, Log: discardLogger()}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: now, Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactDone}},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	unreadable := filepath.Join(dir, now.AddDate(0, 0, -1).Format(time.DateOnly)+".jsonl")
	if err := os.Mkdir(unreadable, 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}
	history := lastCompactions(ledger)
	if !history.Partial {
		t.Fatal("an unreadable day was not told")
	}
	got, ok := history.Last["oak"]
	if !ok || got.Outcome != contracts.CompactDone {
		t.Fatalf("last oak run = %+v, %t, want the run of the day read after the unreadable one", got, ok)
	}
}

func TestLastCompactionsKeepsTheLastSuccessBesideTheLastFailure(t *testing.T) {
	now := time.Now().UTC()
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now, Log: discardLogger()}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: now.Add(-3 * time.Hour), Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactDone}},
		{Time: now.Add(-time.Hour), Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactFailed, Note: "boom"}},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	history := lastCompactions(ledger)
	if succeeded := history.Succeeded["oak"]; succeeded.Outcome != contracts.CompactDone {
		t.Fatalf("succeeded = %+v, want the done run", succeeded)
	}
	if failed := history.Failed["oak"]; failed.Key != clitext.HealthNoteUnknown || !failed.At.Equal(now.Add(-time.Hour)) {
		t.Fatalf("failed = %+v, want the failed run read as an unknown failure", failed)
	}
}

func TestLastCompactionsIgnoresRunsOutsideTheProbeWindow(t *testing.T) {
	now := time.Now().UTC()
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now, Log: discardLogger()}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: now.AddDate(0, 0, -30), Session: "s1", Compaction: &usage.Compaction{Stage: "oak", Outcome: contracts.CompactDone}},
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	history := lastCompactions(ledger)
	if history.Partial {
		t.Fatal("a readable ledger was read as partial")
	}
	if got, ok := history.Last["oak"]; ok {
		t.Fatalf("last oak run = %+v, want none: the run is older than the probe window", got)
	}
}
