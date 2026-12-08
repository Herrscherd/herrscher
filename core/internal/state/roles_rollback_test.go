package state

import "testing"

func seedRoles(s *State) error {
	for _, principal := range []struct{ id, label string }{{"user-1", "Ada"}, {"user-2", "Bob"}, {"user-3", "Cy"}} {
		if _, err := s.SetRole(principal.id, "operator", principal.label); err != nil {
			return err
		}
	}
	return nil
}

func TestRoleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetRole",
			seed: seedRoles,
			mutate: func(s *State) error {
				_, err := s.SetRole("user-1", "viewer", "Ada")
				return err
			},
		},
		{
			name: "RemoveRole",
			seed: seedRoles,
			mutate: func(s *State) error {
				_, err := s.RemoveRole("user-2")
				return err
			},
		},
	})
}
