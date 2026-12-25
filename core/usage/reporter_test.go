package usage

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const transcribedTokens = 10

func unscannedReporter(t *testing.T, now time.Time) *Reporter {
	t.Helper()
	return NewReporter(Needs{
		Transcripts: &TranscriptIndex{Path: filepath.Join(t.TempDir(), "transcripts.json"), Now: func() time.Time { return now }},
		Prices:      &PriceSource{Path: filepath.Join(t.TempDir(), "prices.json")},
	})
}

func transcribedReporter(t *testing.T, now time.Time) *Reporter {
	t.Helper()
	registerFakeBackend(t)
	home := t.TempDir()
	dir := filepath.Join(home, fakeTranscripts)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte("r1 10\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reporter := unscannedReporter(t, now)
	if err := reporter.needs.Transcripts.Scan(t.Context(), []TranscriptSource{{Vendor: fakeKind, Home: home}}); err != nil {
		t.Fatal(err)
	}
	return reporter
}

func limitedReporter(needs Needs, read contracts.LimitReader, names ...string) *Reporter {
	if needs.Limits == nil {
		needs.Limits = &LimitsCache{Now: fakeAt}
	}
	needs.Targets = func() []Target {
		targets := make([]Target, 0, len(names))
		for _, name := range names {
			account := contracts.ProfileName(name)
			targets = append(targets, Target{Vendor: fakeKind, Account: account, Read: read, Access: contracts.ProbeAccess{Account: account}})
		}
		return targets
	}
	return NewReporter(needs)
}

func ledgerTurn(session, account string, at time.Time) Record {
	return Record{Time: at, Session: session, Vendor: fakeKind, Account: account, Model: "opal", In: 7, CacheRead: 300, Cost: 2}
}

func TestSessionRowsKeepTheHerrscherNameWhenVendorTranscriptsCoverTheAccount(t *testing.T) {
	now := fakeAt().Add(time.Hour)
	reporter := transcribedReporter(t, now)
	turn := ledgerTurn("herrscher-name", "", now.Add(-time.Hour))
	turn.InjectedMeasured = true
	turn.InjectedTokens = 400

	spend, _ := reporter.spend([]Record{turn}, Query{Range: Range7d}, now)

	if len(spend.Rows) != 1 || spend.Rows[0].Session != "herrscher-name" {
		t.Fatalf("rows = %+v, want the one herrscher session", spend.Rows)
	}
	row := spend.Rows[0]
	if average, ok := row.Injection.Average(); !ok || average != 400 {
		t.Errorf("injection average = %v, %t, want 400 from the herrscher ledger", average, ok)
	}
	if row.Tokens.CacheRead != 300 || row.CacheRatio == 0 {
		t.Errorf("row = %+v, want its ledger cache reads and a cache share", row)
	}
	if spend.Tokens.CacheRead != 0 || spend.Tokens.In != transcribedTokens {
		t.Errorf("period tokens = %+v, want the vendor transcript totals", spend.Tokens)
	}
}

func TestSessionRowsHaveNoRowForAVendorTranscriptSession(t *testing.T) {
	now := fakeAt().Add(time.Hour)
	reporter := transcribedReporter(t, now)

	spend, _ := reporter.spend(nil, Query{Range: Range7d}, now)

	if len(spend.Rows) != 0 {
		t.Fatalf("rows = %+v, want none for a session only the vendor transcripts know", spend.Rows)
	}
	if spend.Tokens.In != transcribedTokens {
		t.Fatalf("period input tokens = %d, want the transcript turn still counted", spend.Tokens.In)
	}
}

func TestInjectionAverageFollowsTheAccountAndVendorFilters(t *testing.T) {
	now := fakeAt().Add(time.Hour)
	at := now.Add(-time.Minute)
	measuredPro := ledgerTurn("alpha", "pro", at)
	measuredPro.InjectedMeasured = true
	measuredPro.InjectedTokens = 400
	sameTurnOtherModel := ledgerTurn("alpha", "pro", at)
	sameTurnOtherModel.Model = "hazel"
	sameTurnOtherModel.Cost = 0.5
	measuredPerso := ledgerTurn("alpha", "perso", at)
	measuredPerso.Cost = 3
	measuredPerso.InjectedMeasured = true
	measuredPerso.InjectedTokens = 900
	records := []Record{measuredPro, sameTurnOtherModel, measuredPerso}

	cases := []struct {
		name      string
		query     Query
		wantCost  float64
		wantTurns int
		wantTotal int64
	}{
		{name: "the account pro", query: Query{Range: Range7d, Account: AccountKey{Vendor: fakeKind, Account: "pro"}}, wantCost: 2.5, wantTurns: 1, wantTotal: 400},
		{name: "the vendor", query: Query{Range: Range7d, Vendor: fakeKind}, wantCost: 5.5, wantTurns: 2, wantTotal: 1300},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reporter := unscannedReporter(t, now)
			spend, _ := reporter.spend(records, tc.query, now)
			if len(spend.Rows) != 1 {
				t.Fatalf("rows = %+v, want the one session", spend.Rows)
			}
			row := spend.Rows[0]
			if row.Cost != tc.wantCost || spend.Cost != tc.wantCost {
				t.Errorf("row cost %v, period cost %v, want %v for both", row.Cost, spend.Cost, tc.wantCost)
			}
			if row.Injection != (Injection{Turns: tc.wantTurns, Tokens: tc.wantTotal}) {
				t.Errorf("injection = %+v, want %d turns of %d tokens", row.Injection, tc.wantTurns, tc.wantTotal)
			}
		})
	}
}

func TestSpendLeavesTheLedgerItIsGivenUntouched(t *testing.T) {
	now := fakeAt().Add(time.Hour)
	reporter := transcribedReporter(t, now)
	ledger := []Record{ledgerTurn("herrscher-name", "", now.Add(-time.Hour))}

	reporter.spend(ledger, Query{Range: Range7d}, now)

	if len(ledger) != 1 || ledger[0].Session != "herrscher-name" || ledger[0].CacheRead != 300 {
		t.Errorf("ledger = %+v, want the turn it was given, still whole", ledger)
	}
}

func TestLedgerViewsReadTheWeekForAShorterRange(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ledger := Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}
	if err := ledger.Append(t.Context(), []Record{ledgerTurn("old", "", now.Add(-3*24*time.Hour)), ledgerTurn("new", "", now.Add(-time.Hour))}); err != nil {
		t.Fatal(err)
	}
	reporter := NewReporter(Needs{Ledger: ledger})
	views := reporter.ledgerViews(Range24h)
	if views.rangedErr != nil || views.weekErr != nil {
		t.Fatal(views.rangedErr, views.weekErr)
	}
	if len(views.ranged) != 1 || views.ranged[0].Session != "new" {
		t.Errorf("ranged = %+v, want the turn of the last day", views.ranged)
	}
	if len(views.week) != 2 {
		t.Errorf("week = %+v, want both turns of the week", views.week)
	}
}

func TestReportFlagsTheTotalsOnlyWhenAShortWeekFeedsALocalTally(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report contracts.LimitReport
		want   bool
	}{
		{name: "an account counting locally", report: contracts.LimitReport{}, want: true},
		{name: "every account reading its limits", report: contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: 10}}}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reporter := limitedReporter(Needs{Ledger: ledgerWithAnUnreadableDayOfTheWeek(t)}, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
				return tc.report, nil
			}, "")
			got := reporter.Report(t.Context(), Query{Range: Range24h}).LedgerTruncated
			if got != tc.want {
				t.Errorf("LedgerTruncated = %v, want %v", got, tc.want)
			}
		})
	}
}

func ledgerWithAnUnreadableDayOfTheWeek(t *testing.T) Ledger {
	t.Helper()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}
	if err := ledger.Append(t.Context(), []Record{ledgerTurn("old", "", now.Add(-3*24*time.Hour)), ledgerTurn("new", "", now.Add(-time.Hour))}); err != nil {
		t.Fatal(err)
	}
	days, err := os.ReadDir(dir)
	if err != nil || len(days) != 2 {
		t.Fatalf("ledger days = %v, %v, want two", days, err)
	}
	oldDay := filepath.Join(dir, days[0].Name())
	if err = os.Remove(oldDay); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(oldDay, 0o700); err != nil {
		t.Fatal(err)
	}
	return ledger
}

func TestLedgerViewsKeepAnUnreadableOlderDayOutOfAShorterRange(t *testing.T) {
	reporter := NewReporter(Needs{Ledger: ledgerWithAnUnreadableDayOfTheWeek(t)})
	views := reporter.ledgerViews(Range24h)
	if views.rangedErr != nil {
		t.Errorf("ledgerViews(24h) rangedErr = %v, want nil since the unreadable day is outside the range", views.rangedErr)
	}
	if views.weekErr == nil {
		t.Error("ledgerViews(24h) weekErr = nil, want the unreadable day of the week reported")
	}
	if len(views.ranged) != 1 || len(views.week) != 1 {
		t.Errorf("views = %+v, want the readable turn in both", views)
	}
	if week := reporter.ledgerViews(Range7d); week.rangedErr == nil || week.weekErr == nil {
		t.Errorf("ledgerViews(7d) = %+v, want the unreadable day reported for both views", week)
	}
}

func TestWarmReadsNoLimitsWhenItsContextEndsDuringTheLedgerRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var reads atomic.Int32
		ctx, cancel := context.WithCancel(t.Context())
		ledger := Ledger{Dir: t.TempDir(), Now: func() time.Time {
			cancel()
			return time.Now()
		}, Log: slog.New(slog.DiscardHandler)}
		reporter := limitedReporter(Needs{Ledger: ledger}, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
			reads.Add(1)
			return contracts.LimitReport{}, nil
		}, "work")

		reporter.Warm(ctx)
		synctest.Wait()

		if got := reads.Load(); got != 0 {
			t.Fatalf("limits read %d times after the context ended, want none", got)
		}
	})
}
