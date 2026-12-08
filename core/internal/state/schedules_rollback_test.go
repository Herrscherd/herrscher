package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func seedDaily(s *State) error {
	return s.PutSchedule(schedule.Schedule{Name: "daily", Task: "report"})
}

func TestScheduleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "PutSchedule",
			seed: seedDaily,
			mutate: func(s *State) error {
				return s.PutSchedule(schedule.Schedule{Name: "daily", Task: "other"})
			},
		},
		{
			name: "PutScheduleNew",
			seed: noSeed,
			mutate: func(s *State) error {
				return s.PutSchedule(schedule.Schedule{Name: "weekly", Task: "report"})
			},
		},
		{
			name: "RemoveSchedule",
			seed: seedDaily,
			mutate: func(s *State) error {
				_, err := s.RemoveSchedule("daily")
				return err
			},
		},
		{
			name: "SetSchedulePaused",
			seed: seedDaily,
			mutate: func(s *State) error {
				_, err := s.SetSchedulePaused("daily", true)
				return err
			},
		},
		{
			name: "StampScheduleRun",
			seed: seedDaily,
			mutate: func(s *State) error {
				return s.StampScheduleRun("daily", "2026-12-08T10:00:00Z")
			},
		},
	})
}
