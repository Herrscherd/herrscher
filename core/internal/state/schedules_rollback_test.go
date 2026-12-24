package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func seedSchedules(s *State) error {
	for _, name := range []string{"daily", "weekly", "hourly"} {
		if err := s.PutSchedule(schedule.Schedule{Name: name, Task: "report"}); err != nil {
			return err
		}
	}
	return nil
}

func TestScheduleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "PutSchedule",
			seed: seedSchedules,
			mutate: func(s *State) error {
				return s.PutSchedule(schedule.Schedule{Name: "daily", Task: "other"})
			},
		},
		{
			name: "PutScheduleNew",
			seed: seedSchedules,
			mutate: func(s *State) error {
				return s.PutSchedule(schedule.Schedule{Name: "monthly", Task: "report"})
			},
		},
		{
			name: "RemoveSchedule",
			seed: seedSchedules,
			mutate: func(s *State) error {
				_, err := s.RemoveSchedule("weekly", authz.PersonActor(authz.LocalPersonID))
				return err
			},
		},
		{
			name: "SetSchedulePaused",
			seed: seedSchedules,
			mutate: func(s *State) error {
				_, err := s.SetSchedulePaused("daily", true, authz.PersonActor(authz.LocalPersonID))
				return err
			},
		},
		{
			name: "StampScheduleRun",
			seed: seedSchedules,
			mutate: func(s *State) error {
				return s.StampScheduleRun("daily", "2026-12-08T10:00:00Z")
			},
		},
	})
}
