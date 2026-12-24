package usage

import "testing"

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
