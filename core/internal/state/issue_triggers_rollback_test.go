package state

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

const (
	rollbackRepo  = "org/repo"
	otherRepo     = "org/other"
	rollbackIssue = 9
)

func watchSinceTime() time.Time {
	return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func watchAdvancedTime() time.Time {
	return watchSinceTime().Add(time.Hour)
}

func rollbackFilters() []string {
	return []string{"open", "closed", "labels"}
}

func seedClaimedIssues(s *State) error {
	for _, number := range []int{7, rollbackIssue, 11} {
		if _, err := s.ClaimIssue(rollbackRepo, number, "lead"); err != nil {
			return err
		}
	}
	return nil
}

func seedWatchedRepo(s *State) error {
	if err := seedClaimedIssues(s); err != nil {
		return err
	}
	for _, filter := range rollbackFilters() {
		if _, err := s.AdvanceIssueWatch(rollbackRepo, filter, issuetrigger.Watch{}, issuetrigger.Watch{Since: watchSinceTime()}); err != nil {
			return err
		}
	}
	return nil
}

func seedAtTheTakenBound(s *State) error {
	for number := 1; number <= maxTakenIssues; number++ {
		if _, err := s.ClaimIssue(rollbackRepo, number, "lead"); err != nil {
			return err
		}
	}
	return nil
}

func TestIssueTriggerMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AdvanceIssueWatch",
			seed: seedWatchedRepo,
			mutate: func(s *State) error {
				_, err := s.AdvanceIssueWatch(rollbackRepo, "open", issuetrigger.Watch{Since: watchSinceTime()}, issuetrigger.Watch{Since: watchAdvancedTime()})
				return err
			},
		},
		{
			name: "AdvanceIssueWatchNewRepo",
			seed: seedClaimedIssues,
			mutate: func(s *State) error {
				_, err := s.AdvanceIssueWatch(otherRepo, "open", issuetrigger.Watch{}, issuetrigger.Watch{Since: watchAdvancedTime()})
				return err
			},
		},
		{
			name: "ClaimIssue",
			seed: seedClaimedIssues,
			mutate: func(s *State) error {
				_, err := s.ClaimIssue(rollbackRepo, 8, "lead")
				return err
			},
		},
		{
			name: "ClaimIssueAtTheTakenBound",
			seed: seedAtTheTakenBound,
			mutate: func(s *State) error {
				_, err := s.ClaimIssue(rollbackRepo, maxTakenIssues+1, "lead")
				return err
			},
		},
		{
			name: "ReleaseIssue",
			seed: seedClaimedIssues,
			mutate: func(s *State) error {
				return s.ReleaseIssue(rollbackRepo, rollbackIssue)
			},
		},
	})
}
