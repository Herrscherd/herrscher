package state

import (
	"testing"
	"time"
)

const rollbackRepo = "org/repo"

func seedClaimedIssue(s *State) error {
	_, err := s.ClaimIssue(rollbackRepo, 7, "lead")
	return err
}

func TestIssueTriggerMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AdvanceIssueWatchNewRepo",
			seed: noSeed,
			mutate: func(s *State) error {
				_, err := s.AdvanceIssueWatch(rollbackRepo, "open", IssueWatch{}, IssueWatch{Since: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)})
				return err
			},
		},
		{
			name: "ClaimIssue",
			seed: noSeed,
			mutate: func(s *State) error {
				_, err := s.ClaimIssue(rollbackRepo, 8, "lead")
				return err
			},
		},
		{
			name: "ReleaseIssue",
			seed: seedClaimedIssue,
			mutate: func(s *State) error {
				return s.ReleaseIssue(rollbackRepo, 7)
			},
		},
	})
}
