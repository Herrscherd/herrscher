package forge

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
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

func TestNewPullRequestRecordKeepsTheLineCountsOnlyWhenTheForgeGivesThem(t *testing.T) {
	zero := 0
	seven := 7
	absent := NewPullRequestRecord(42, forge.PullRequest{})
	if absent.Added != nil || absent.Removed != nil {
		t.Fatalf("counts = %v/%v, want absent when the forge gave none", absent.Added, absent.Removed)
	}
	given := NewPullRequestRecord(42, forge.PullRequest{Additions: &zero, Deletions: &seven})
	if given.Added == nil || *given.Added != 0 || given.Removed == nil || *given.Removed != 7 {
		t.Fatalf("counts = %v/%v, want 0 and 7 as the forge gave them", given.Added, given.Removed)
	}
}

func TestPullRequestRecordSameAsComparesLineCountsByValue(t *testing.T) {
	first, second := 3, 3
	other := 4
	base := PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}
	withCounts := func(added, removed *int) PullRequestRecord {
		record := base
		record.Added = added
		record.Removed = removed
		return record
	}
	if !withCounts(&first, nil).SameAs(withCounts(&second, nil)) {
		t.Fatal("equal line counts held in distinct pointers must be the same record")
	}
	if withCounts(&first, nil).SameAs(withCounts(&other, nil)) {
		t.Fatal("a changed added count must be a different record")
	}
	if withCounts(&first, nil).SameAs(withCounts(nil, nil)) {
		t.Fatal("a count given against an absent count must be a different record")
	}
	if withCounts(nil, nil).SameAs(withCounts(nil, &other)) {
		t.Fatal("a changed removed count must be a different record")
	}
	renamed := base
	renamed.Title = "other"
	if base.SameAs(renamed) {
		t.Fatal("a changed title must be a different record")
	}
}
