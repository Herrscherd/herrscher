package usage

import (
	"testing"
	"time"
)

func TestAnOwnerSignsEveryRecordAndKeepsWhatTheTurnMeasured(t *testing.T) {
	records := []Record{{Session: "alpha", Model: "opal", Cost: 2, Account: "stale"}, {Session: "alpha", In: 7}}

	Owner{Vendor: "cedar", Account: ConnectionAccount("banyan:work"), Person: "ada", Connection: "banyan:work", Project: "p1", Subscription: true}.Own(records)

	want := []Record{
		{Session: "alpha", Model: "opal", Cost: 2, Vendor: "cedar", Account: "connection:banyan:work", Person: "ada", Connection: "banyan:work", Project: "p1", Subscription: true},
		{Session: "alpha", In: 7, Vendor: "cedar", Account: "connection:banyan:work", Person: "ada", Connection: "banyan:work", Project: "p1", Subscription: true},
	}
	for index := range records {
		if jsonOf(t, records[index]) != jsonOf(t, want[index]) {
			t.Errorf("record %d = %+v, want %+v", index, records[index], want[index])
		}
	}
}

func TestTheOwnerIsNamedAfterWhatPaysForItsTurns(t *testing.T) {
	held := func(connection string) bool { return connection == "banyan:work" }
	for _, tc := range []struct {
		name  string
		owner Owner
		want  string
	}{
		{name: "token held", owner: Owner{Connection: "banyan:work"}, want: "connection:banyan:work"},
		{name: "no token held", owner: Owner{Connection: "banyan:plain"}, want: ""},
		{name: "account chosen", owner: Owner{Connection: "banyan:work", Account: "pro"}, want: "pro"},
		{name: "no connection", owner: Owner{}, want: ""},
		{name: "account of a host", owner: Owner{Host: "box", Account: "pro"}, want: "host:box:pro"},
		{name: "default account of a host", owner: Owner{Host: "box"}, want: "host:box"},
		{name: "token held for a session of a host", owner: Owner{Host: "box", Connection: "banyan:work"}, want: "connection:banyan:work"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.owner.NamePayer(held).Account; got != tc.want {
				t.Errorf("account = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAQueryCountsATurnUnderTheAccountOfItsOwnerOnly(t *testing.T) {
	now := fakeAt().Add(time.Hour)
	records := []Record{ledgerTurn("alpha", "stale", now.Add(-time.Minute))}
	Owner{Vendor: fakeKind, Account: "pro"}.Own(records)
	reporter := unscannedReporter(t, now)

	for account, want := range map[string]struct {
		rows int
		cost float64
	}{"pro": {rows: 1, cost: 2}, "stale": {}} {
		spend, _ := reporter.spend(records, Query{Range: Range7d, Account: AccountKey{Vendor: fakeKind, Account: account}}, now)
		if len(spend.Rows) != want.rows || spend.Cost != want.cost {
			t.Errorf("spend of %q = %+v, want %+v", account, spend, want)
		}
	}
}
