package state

import "testing"

func seedRole(s *State) error {
	_, err := s.SetRole("user-1", "operator", "Ada")
	return err
}

func TestRoleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetRole",
			seed: noSeed,
			mutate: func(s *State) error {
				_, err := s.SetRole("user-2", "viewer", "Bob")
				return err
			},
		},
		{
			name: "RemoveRole",
			seed: seedRole,
			mutate: func(s *State) error {
				_, err := s.RemoveRole("user-1")
				return err
			},
		},
	})
}
