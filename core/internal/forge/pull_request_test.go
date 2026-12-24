package forge

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPullRequestRecordIsKnownOnlyWithANumberAndAForgeState(t *testing.T) {
	cases := []struct {
		name   string
		record PullRequestRecord
		want   bool
	}{
		{"no pull request", PullRequestRecord{}, false},
		{"negative number", PullRequestRecord{Number: -1, State: contracts.PullRequestOpen}, false},
		{"number without state", PullRequestRecord{Number: 42}, false},
		{"number with unnamed state", PullRequestRecord{Number: 42, State: contracts.PullRequestState(99)}, false},
		{"open", PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}, true},
		{"closed", PullRequestRecord{Number: 42, State: contracts.PullRequestClosed}, true},
		{"merged", PullRequestRecord{Number: 42, State: contracts.PullRequestMerged}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.record.Known(); got != tc.want {
				t.Fatalf("Known() = %t for %+v, want %t", got, tc.record, tc.want)
			}
		})
	}
}
