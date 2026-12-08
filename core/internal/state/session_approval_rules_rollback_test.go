package state

import "testing"

func seedLeadRules(s *State) error {
	if err := seedLead(s); err != nil {
		return err
	}
	for _, rule := range []string{rollbackRule, rollbackMiddleRule, rollbackLastRule} {
		if _, err := s.AddSessionApprovalRule("lead", rule); err != nil {
			return err
		}
	}
	return nil
}

func TestSessionApprovalRuleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddSessionApprovalRule",
			seed: seedLeadRules,
			mutate: func(s *State) error {
				_, err := s.AddSessionApprovalRule("lead", "allow fs.write")
				return err
			},
		},
		{
			name: "RemoveSessionApprovalRule",
			seed: seedLeadRules,
			mutate: func(s *State) error {
				_, err := s.RemoveSessionApprovalRule("lead", rollbackMiddleRule)
				return err
			},
		},
	})
}
