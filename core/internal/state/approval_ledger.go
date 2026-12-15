package state

import "time"

const ledgerDayLayout = "2006-01-02"

// RecordApproval counts one approval granted on the local day of now, starting the count afresh whenever the local day changes.
func (s *State) RecordApproval(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousDay, previousCount := s.ApprovalDay, s.ApprovalCount
	day := now.Format(ledgerDayLayout)
	if day != s.ApprovalDay {
		s.ApprovalDay, s.ApprovalCount = day, 0
	}
	s.ApprovalCount++
	return s.saveOrRevertLocked(func() { s.ApprovalDay, s.ApprovalCount = previousDay, previousCount })
}

// ApprovalsOn returns the approvals granted on the local day of now.
func (s *State) ApprovalsOn(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ApprovalDay != now.Format(ledgerDayLayout) {
		return 0
	}
	return s.ApprovalCount
}
