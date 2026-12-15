package state

import "time"

const (
	MinApprovalWait = time.Minute
	MaxApprovalWait = time.Hour
	MaxSessionCost  = 1000.0
)

type ExecutionDefaults struct {
	ApprovalWait time.Duration
	Mode         string
	SessionCost  float64
}

func (s *State) ExecutionDefaults() ExecutionDefaults {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ExecutionDefaults{
		ApprovalWait: s.approvalWaitLocked(),
		Mode:         s.DefaultApprovalMode,
		SessionCost:  s.DefaultSessionCost,
	}
}

func (s *State) SetExecutionDefaults(defaults ExecutionDefaults) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousTimeout, previousMode, previousCost := s.ApprovalTimeout, s.DefaultApprovalMode, s.DefaultSessionCost
	s.ApprovalTimeout = defaults.ApprovalWait.String()
	s.DefaultApprovalMode = defaults.Mode
	s.DefaultSessionCost = defaults.SessionCost
	return s.saveOrRevertLocked(func() {
		s.ApprovalTimeout = previousTimeout
		s.DefaultApprovalMode = previousMode
		s.DefaultSessionCost = previousCost
	})
}
