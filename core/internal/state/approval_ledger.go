package state

import "time"

const ledgerDayLayout = "2006-01-02"

// RecordApproval counts one approval granted on the local day of now, and counts it as remote when it came from a gateway or a device on the network. Both counts start afresh whenever the local day changes.
func (s *State) RecordApproval(now time.Time, remote bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousDay, previousCount, previousRemote := s.ApprovalDay, s.ApprovalCount, s.ApprovalRemote
	day := now.Format(ledgerDayLayout)
	if day != s.ApprovalDay {
		s.ApprovalDay, s.ApprovalCount, s.ApprovalRemote = day, 0, 0
	}
	s.ApprovalCount++
	if remote {
		s.ApprovalRemote++
	}
	return s.saveOrRevertLocked(func() { s.ApprovalDay, s.ApprovalCount, s.ApprovalRemote = previousDay, previousCount, previousRemote })
}

// ApprovalsOn returns the approvals granted on the local day of now, and how many of them came from a remote origin.
func (s *State) ApprovalsOn(now time.Time) (granted, remote int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ApprovalDay != now.Format(ledgerDayLayout) {
		return 0, 0
	}
	return s.ApprovalCount, s.ApprovalRemote
}
