package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/usage"
)

func TestUsageQueryMatchesTheVendorAndTheAccount(t *testing.T) {
	cases := []struct {
		query   usageQuery
		vendor  string
		account string
		want    bool
	}{
		{query: usageQuery{}, vendor: "cedar", want: true},
		{query: usageQuery{vendor: "banyan"}, vendor: "cedar", want: false},
		{query: usageQuery{vendor: "banyan"}, vendor: "banyan", account: "pro", want: true},
		{query: usageQuery{vendor: "banyan", account: usage.AccountKey{Vendor: "banyan", Account: "pro"}}, vendor: "banyan", account: "perso", want: false},
	}
	for _, tt := range cases {
		if got := tt.query.matches(tt.vendor, tt.account); got != tt.want {
			t.Errorf("%+v matches %s/%s = %v, want %v", tt.query, tt.vendor, tt.account, got, tt.want)
		}
	}
}

func TestUsageQueryFiltersCompactionsLikeTurns(t *testing.T) {
	query := usageQuery{vendor: "banyan", account: usage.AccountKey{Vendor: "banyan", Account: "pro"}}
	stage := &usage.Compaction{Stage: "oak"}
	cases := []struct {
		name   string
		record usage.Record
		want   bool
	}{
		{name: "a compaction of the account", record: usage.Record{Vendor: "banyan", Account: "pro", Compaction: stage}, want: true},
		{name: "a compaction of another account", record: usage.Record{Vendor: "banyan", Account: "perso", Compaction: stage}},
		{name: "a compaction of another vendor", record: usage.Record{Vendor: "cedar", Account: "pro", Compaction: stage}},
		{name: "a compaction without account", record: usage.Record{Compaction: stage}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := query.keeps(tc.record); got != tc.want {
				t.Fatalf("keeps = %v, want %v", got, tc.want)
			}
		})
	}
}
