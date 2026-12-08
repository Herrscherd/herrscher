package state

import "testing"

func seedLeadRule(s *State) error {
	if err := seedLead(s); err != nil {
		return err
	}
	_, err := s.AddSessionApprovalRule("lead", rollbackRule)
	return err
}

func TestSessionApprovalRuleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddSessionApprovalRule",
			seed: seedLead,
			mutate: func(s *State) error {
				_, err := s.AddSessionApprovalRule("lead", rollbackRule)
				return err
			},
		},
		{
			name: "RemoveSessionApprovalRule",
			seed: seedLeadRule,
			mutate: func(s *State) error {
				_, err := s.RemoveSessionApprovalRule("lead", rollbackRule)
				return err
			},
		},
	})
}
