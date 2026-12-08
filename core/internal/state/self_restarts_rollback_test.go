package state

import (
	"testing"
	"time"
)

func restartTime() time.Time {
	return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func seedRestarts(s *State) error {
	for _, session := range []string{"lead", "other", "third"} {
		if err := s.RecordSelfRestart(session, restartTime(), restartTime().Add(-time.Hour)); err != nil {
			return err
		}
	}
	return nil
}

func TestSelfRestartMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "RecordSelfRestart",
			seed: seedRestarts,
			mutate: func(s *State) error {
				return s.RecordSelfRestart("fourth", restartTime().Add(time.Minute), restartTime().Add(-time.Hour))
			},
		},
		{
			name: "ForgetRestartResume",
			seed: seedRestarts,
			mutate: func(s *State) error {
				return s.ForgetRestartResume("other")
			},
		},
		{
			name: "TakeRestartResumes",
			seed: seedRestarts,
			mutate: func(s *State) error {
				_, err := s.TakeRestartResumes()
				return err
			},
		},
	})
}
