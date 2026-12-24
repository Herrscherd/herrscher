package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const (
	rollbackRule       = "allow fs.read"
	rollbackMiddleRule = "allow net.dial"
	rollbackLastRule   = "allow exec.run"
)

func seedApprovalRules(s *State) error {
	for _, rule := range []string{rollbackRule, rollbackMiddleRule, rollbackLastRule} {
		if err := s.AddApprovalRule(rule, approval.OriginManual); err != nil {
			return err
		}
	}
	return nil
}

func TestApprovalRuleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddApprovalRule",
			seed: seedApprovalRules,
			mutate: func(s *State) error {
				return s.AddApprovalRule("allow fs.write", approval.OriginManual)
			},
		},
		{
			name: "RemoveApprovalRule",
			seed: seedApprovalRules,
			mutate: func(s *State) error {
				_, err := s.RemoveApprovalRule(rollbackMiddleRule)
				return err
			},
		},
	})
}
