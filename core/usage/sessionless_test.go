package usage

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

type sessionlessJournal struct {
	records []Record
}

func (j sessionlessJournal) LocalNow() time.Time { return testNow() }

func (j sessionlessJournal) Records(Range) ([]Record, error) { return j.records, nil }

func (j sessionlessJournal) RecordsFrom(time.Time) ([]Record, error) { return j.records, nil }

func sessionlessRecord(cost float64) Record {
	return Record{Time: testNow().Add(-time.Hour), Vendor: "banyan", Model: "opal", In: 10, Out: 5, Cost: cost}
}

func TestSummarizeCountsSessionlessRecordsInTotalsButNotAsSessions(t *testing.T) {
	records := []Record{sessionRecord("alpha", 2, 100, 0, 0), sessionlessRecord(3)}
	spend := Summarize(records, Range24h, testNow(), AccountKey{})
	if spend.Sessions != 1 {
		t.Fatalf("Sessions = %d, want 1: a record without session is no session", spend.Sessions)
	}
	if spend.Cost != 5 {
		t.Fatalf("Cost = %v, want 5", spend.Cost)
	}
	if len(spend.Models) != 1 || spend.Models[0].Model != "opal" || spend.Models[0].Cost != 5 {
		t.Fatalf("Models = %+v, want opal at 5", spend.Models)
	}
}

func TestDaySpendCountsSessionlessRecords(t *testing.T) {
	reporter := NewReporter(Needs{Ledger: sessionlessJournal{records: []Record{sessionRecord("alpha", 2, 0, 0, 0), sessionlessRecord(3)}}})
	got, err := reporter.DaySpend(true)
	if err != nil {
		t.Fatal(err)
	}
	if got != 5 {
		t.Fatalf("DaySpend = %v, want 5", got)
	}
}

func TestAPeriodOfSessionlessSpendShowsItsCost(t *testing.T) {
	spend := Summarize([]Record{sessionlessRecord(3)}, Range24h, testNow(), AccountKey{})
	snapshot := Snapshot{Range: Range24h, Spend: spend}
	messages := clitext.NewMessages()
	panel, err := CostPanel(snapshot, messages, i18n.English, time.UTC, termpaint.Palette{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	report, err := CostLines(snapshot, messages, i18n.English, time.UTC, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	for name, lines := range map[string][]string{"panel": panel, "report": report} {
		if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "$3.00") {
			t.Errorf("%s hides the cost of a period without session:\n%s", name, joined)
		}
	}
}
