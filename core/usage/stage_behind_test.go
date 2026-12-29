package usage

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const prunerStage = "prune"

func stageRecord(at time.Time, vendor, session, passage, stage string, outcome contracts.CompactOutcome) Record {
	return Record{Time: at, Session: session, Vendor: vendor, Compaction: &Compaction{Stage: stage, Passage: passage, Outcome: outcome}}
}

func stageNamed(stages []StageUsage, name string) StageUsage {
	for index := range stages {
		if stages[index].Stage == name {
			return stages[index]
		}
	}
	return StageUsage{}
}

func TestStageBehindCountsSessionsWhereTheBackendRanAfterTheStage(t *testing.T) {
	at := testNow().Add(-time.Hour)
	records := []Record{
		stageRecord(at, "vendor-a", "s1", "p1", prunerStage, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s1", "p1", backend.CompactStageBackend, contracts.CompactShort),
		stageRecord(at, "vendor-a", "s2", "p2", prunerStage, contracts.CompactFailed),
		stageRecord(at, "vendor-a", "s3", "", prunerStage, contracts.CompactShort),
		stageRecord(at, "vendor-a", "s3", "", backend.CompactStageBackend, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s4", "p4", backend.CompactStageBackend, contracts.CompactDone),
		stageRecord(at, "vendor-b", "s5", "p5", prunerStage, contracts.CompactDone),
		stageRecord(at, "vendor-b", "s5", "p5", backend.CompactStageBackend, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s6", "p6", prunerStage, contracts.CompactSkipped),
		stageRecord(at, "vendor-a", "s6", "p6", backend.CompactStageBackend, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s7", "p7", prunerStage, contracts.CompactDryRun),
		stageRecord(at, "vendor-a", "s7", "p7", backend.CompactStageBackend, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s8", "p8", prunerStage, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s8", "p8", backend.CompactStageBackend, contracts.CompactSkipped),
		stageRecord(at, "vendor-a", "s9", "p9", prunerStage, contracts.CompactFailed),
		stageRecord(at, "vendor-a", "s9", "p9", backend.CompactStageBackend, contracts.CompactDryRun),
	}
	tests := []struct {
		name         string
		key          AccountKey
		wantRuns     int
		wantSessions int
		wantBehind   int
	}{
		{name: "every vendor counted when the key is zero", wantRuns: 8, wantSessions: 6, wantBehind: 3},
		{name: "only the vendor of the key counted", key: AccountKey{Vendor: "vendor-a"}, wantRuns: 7, wantSessions: 5, wantBehind: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stage := stageNamed(stageUsages(records, time.Time{}, tc.key), prunerStage)
			if stage.Runs != tc.wantRuns || stage.Sessions != tc.wantSessions || stage.Behind != tc.wantBehind {
				t.Fatalf("runs, sessions, behind = %d, %d, %d, want %d, %d, %d", stage.Runs, stage.Sessions, stage.Behind, tc.wantRuns, tc.wantSessions, tc.wantBehind)
			}
		})
	}
}

func TestStageBehindDoesNotDependOnTheOrderOfTheRecords(t *testing.T) {
	at := testNow().Add(-time.Hour)
	records := []Record{
		stageRecord(at, "vendor-a", "s1", "p1", prunerStage, contracts.CompactDone),
		stageRecord(at, "vendor-a", "s1", "p1", backend.CompactStageBackend, contracts.CompactShort),
		stageRecord(at, "vendor-a", "s2", "p2", prunerStage, contracts.CompactFailed),
		stageRecord(at, "vendor-a", "s2", "p2", backend.CompactStageBackend, contracts.CompactDone),
	}
	reversed := slices.Clone(records)
	slices.Reverse(reversed)
	for _, order := range [][]Record{records, reversed} {
		stage := stageNamed(stageUsages(order, time.Time{}, AccountKey{}), prunerStage)
		if stage.Sessions != 2 || stage.Behind != 2 {
			t.Fatalf("sessions, behind = %d, %d, want 2, 2", stage.Sessions, stage.Behind)
		}
	}
}

func TestStageBehindShare(t *testing.T) {
	tests := []struct {
		name  string
		stage StageUsage
		want  float64
	}{
		{name: "nothing attempted", stage: StageUsage{}, want: 0},
		{name: "one session of two behind", stage: StageUsage{Sessions: 2, Behind: 1}, want: 50},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.stage.BehindShare(); got != tc.want {
				t.Fatalf("BehindShare() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCompactionsFollowTheAccountFilterLikeTurns(t *testing.T) {
	at := testNow().Add(-time.Hour)
	unattributed := stageRecord(at, "", "s1", "", prunerStage, contracts.CompactDone)
	pro := stageRecord(at, "vendor-a", "s1", "", prunerStage, contracts.CompactDone)
	pro.Account = "pro"
	perso := stageRecord(at, "vendor-a", "s1", "", prunerStage, contracts.CompactDone)
	perso.Account = "perso"
	records := []Record{unattributed, pro, perso}
	tests := []struct {
		name string
		key  AccountKey
		want int
	}{
		{name: "no filter keeps the unaccounted record too", want: 3},
		{name: "an account filter leaves the unaccounted record out", key: AccountKey{Vendor: "vendor-a", Account: "pro"}, want: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spend := Summarize(records, Range7d, testNow(), tc.key)
			if got := stageNamed(spend.Stages, prunerStage).Runs; got != tc.want {
				t.Fatalf("runs = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestPriceCompactionsPricesTheRemovedTokensAtTheCacheReadRate(t *testing.T) {
	const priceList = `{"banyan-opal-4-1": {"input_cost_per_token": 0.000015, "output_cost_per_token": 0.000075, "cache_read_input_token_cost": 0.0000015}}`
	book, err := ParsePrices([]byte(priceList))
	if err != nil {
		t.Fatalf("ParsePrices: %v", err)
	}
	const removed = 1000
	tests := []struct {
		name         string
		book         PriceBook
		record       Record
		wantSaved    float64
		wantUnpriced bool
	}{
		{
			name:      "a known model saves its removed tokens at the cache read rate",
			book:      book,
			record:    Record{Model: "banyan-opal-4-1", Compaction: &Compaction{Stage: prunerStage, TokensRemoved: removed}},
			wantSaved: 0.0015,
		},
		{
			name:         "an unknown model is unpriced, never zero dollars",
			book:         book,
			record:       Record{Model: "inconnu", Compaction: &Compaction{Stage: prunerStage, TokensRemoved: removed}},
			wantUnpriced: true,
		},
		{
			name:         "no price list at all leaves every compaction unpriced",
			record:       Record{Model: "banyan-opal-4-1", Compaction: &Compaction{Stage: prunerStage, TokensRemoved: removed}},
			wantUnpriced: true,
		},
		{
			name:   "a record without compaction is left alone",
			book:   book,
			record: Record{Model: "banyan-opal-4-1", In: 10},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			records := []Record{tc.record}
			tc.book.PriceCompactions(records)
			got := records[0]
			if math.Abs(got.Saved-tc.wantSaved) > 1e-12 || got.Unpriced != tc.wantUnpriced {
				t.Fatalf("saved = %v, unpriced = %t, want %v, %t", got.Saved, got.Unpriced, tc.wantSaved, tc.wantUnpriced)
			}
		})
	}
}

func assertCompactionLines(t *testing.T, stage StageUsage, lang i18n.Language, want, notWant []string) {
	t.Helper()
	snapshot := Snapshot{Spend: Spend{Stages: []StageUsage{stage}}}
	lines, err := CompactionLines(snapshot, clitext.NewMessages(), lang, termpaint.Palette{})
	if err != nil {
		t.Fatalf("CompactionLines: %v", err)
	}
	body := strings.Join(lines, "\n")
	for _, text := range want {
		if !strings.Contains(body, text) {
			t.Fatalf("lines = %q, want them to contain %q", body, text)
		}
	}
	for _, text := range notWant {
		if strings.Contains(body, text) {
			t.Fatalf("lines = %q, want them not to contain %q", body, text)
		}
	}
}

func TestCompactionLinesShowsTheBehindShareAndTheSaving(t *testing.T) {
	priced := StageUsage{Stage: prunerStage, Runs: 2, Outcomes: outcomeCounts(contracts.CompactDone, contracts.CompactFailed), Saved: 1.5, Sessions: 2, Behind: 1}
	tests := []struct {
		name    string
		stage   StageUsage
		want    []string
		notWant []string
	}{
		{
			name:  "english behind share and a priced saving",
			stage: priced,
			want:  []string{"backend ran after it in 50 % of sessions (1 of 2)", "estimated saving $1.50"},
		},
		{
			name:    "unknown price says so and shows no amount",
			stage:   StageUsage{Stage: prunerStage, Runs: 2, Outcomes: outcomeCounts(contracts.CompactDone), UnpricedRuns: 2},
			want:    []string{"saving: unknown price"},
			notWant: []string{"$"},
		},
		{
			name:  "partly unknown price shows the amount and the count",
			stage: StageUsage{Stage: prunerStage, Runs: 2, Outcomes: outcomeCounts(contracts.CompactDone), Saved: 1.5, UnpricedRuns: 1},
			want:  []string{"estimated saving $1.50", "unknown price for 1 of 2"},
		},
		{
			name:    "no attempt means no behind line",
			stage:   StageUsage{Stage: prunerStage, Runs: 1, Outcomes: outcomeCounts(contracts.CompactDryRun)},
			notWant: []string{"backend ran after it"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertCompactionLines(t, tc.stage, i18n.English, tc.want, tc.notWant)
		})
	}
}
