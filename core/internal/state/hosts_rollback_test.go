package state

import "testing"

func seedHost(s *State) error { return s.AddHost(Host{Name: "build1"}) }

func TestHostMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddHost",
			seed: noSeed,
			mutate: func(s *State) error {
				return s.AddHost(Host{Name: "build2", SSH: "build2.local"})
			},
		},
		{
			name: "UpdateHost",
			seed: seedHost,
			mutate: func(s *State) error {
				_, err := s.UpdateHost("build1", func(h *Host) error {
					h.MaxSessions = 3
					return nil
				})
				return err
			},
		},
		{
			name: "RemoveHost",
			seed: seedHost,
			mutate: func(s *State) error {
				_, err := s.RemoveHost("build1")
				return err
			},
		},
	})
}
