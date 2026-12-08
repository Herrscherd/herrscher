package state

import "testing"

const rollbackRule = "allow fs.read"

func seedApprovalRule(s *State) error {
	return s.AddApprovalRule(rollbackRule)
}

func TestApprovalRuleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddApprovalRule",
			seed: noSeed,
			mutate: func(s *State) error {
				return s.AddApprovalRule(rollbackRule)
			},
		},
		{
			name: "RemoveApprovalRule",
			seed: seedApprovalRule,
			mutate: func(s *State) error {
				_, err := s.RemoveApprovalRule(rollbackRule)
				return err
			},
		},
	})
}
