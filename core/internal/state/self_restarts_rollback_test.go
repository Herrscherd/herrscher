package state

import (
	"testing"
	"time"
)

func restartTime() time.Time {
	return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func seedRestart(s *State) error {
	return s.RecordSelfRestart("lead", restartTime(), restartTime().Add(-time.Hour))
}

func TestSelfRestartMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "RecordSelfRestart",
			seed: seedRestart,
			mutate: func(s *State) error {
				return s.RecordSelfRestart("other", restartTime().Add(time.Minute), restartTime().Add(-time.Hour))
			},
		},
		{
			name: "ForgetRestartResume",
			seed: seedRestart,
			mutate: func(s *State) error {
				return s.ForgetRestartResume("lead")
			},
		},
		{
			name: "TakeRestartResumes",
			seed: seedRestart,
			mutate: func(s *State) error {
				_, err := s.TakeRestartResumes()
				return err
			},
		},
	})
}
