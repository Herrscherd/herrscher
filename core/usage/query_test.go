package usage

import (
	"testing"
)

func TestQueryMatchesTheVendorAndTheAccount(t *testing.T) {
	cases := []struct {
		query   Query
		vendor  string
		account string
		want    bool
	}{
		{query: Query{}, vendor: "cedar", want: true},
		{query: Query{Vendor: "banyan"}, vendor: "cedar", want: false},
		{query: Query{Vendor: "banyan"}, vendor: "banyan", account: "pro", want: true},
		{query: Query{Vendor: "banyan", Account: AccountKey{Vendor: "banyan", Account: "pro"}}, vendor: "banyan", account: "perso", want: false},
	}
	for _, tt := range cases {
		if got := tt.query.matches(tt.vendor, tt.account); got != tt.want {
			t.Errorf("%+v matches %s/%s = %v, want %v", tt.query, tt.vendor, tt.account, got, tt.want)
		}
	}
}

func TestQueryFiltersCompactionsLikeTurns(t *testing.T) {
	query := Query{Vendor: "banyan", Account: AccountKey{Vendor: "banyan", Account: "pro"}}
	stage := &Compaction{Stage: "oak"}
	cases := []struct {
		name   string
		record Record
		want   bool
	}{
		{name: "a compaction of the account", record: Record{Vendor: "banyan", Account: "pro", Compaction: stage}, want: true},
		{name: "a compaction of another account", record: Record{Vendor: "banyan", Account: "perso", Compaction: stage}},
		{name: "a compaction of another vendor", record: Record{Vendor: "cedar", Account: "pro", Compaction: stage}},
		{name: "a compaction without account", record: Record{Compaction: stage}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(query.filter([]Record{tc.record})) == 1; got != tc.want {
				t.Fatalf("kept = %v, want %v", got, tc.want)
			}
		})
	}
}
