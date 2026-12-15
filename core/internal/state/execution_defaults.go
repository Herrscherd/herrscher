package state

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const (
	// MinApprovalWait is the shortest answer wait the daemon defaults accept.
	MinApprovalWait = time.Minute
	// MaxApprovalWait is the longest answer wait the daemon defaults accept, the common ceiling of the approval paths.
	MaxApprovalWait = 13*time.Minute + 30*time.Second
	// MaxSessionCost is the largest default session cost cap the daemon accepts.
	MaxSessionCost = 1000.0
)

// ExecutionDefaults holds the daemon-wide approval wait, approval mode and session cost cap applied to sessions that do not set their own.
type ExecutionDefaults struct {
	ApprovalWait time.Duration
	Mode         string
	SessionCost  float64
}

// ExecutionDefaults returns the daemon-wide defaults as they stand now.
func (s *State) ExecutionDefaults() ExecutionDefaults {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.executionDefaultsLocked()
}

// ChangeExecutionDefaults computes the next defaults from the current ones under the state lock and saves them only when they differ, so no concurrent change is lost between the read and the write; a failed change or save leaves the defaults as they were.
func (s *State) ChangeExecutionDefaults(change func(ExecutionDefaults) (ExecutionDefaults, error)) (ExecutionDefaults, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.executionDefaultsLocked()
	next, err := change(current)
	if err != nil {
		return ExecutionDefaults{}, err
	}
	if next == current {
		return next, nil
	}
	previousTimeout, previousMode, previousCost := s.ApprovalTimeout, s.DefaultApprovalMode, s.DefaultSessionCost
	s.ApprovalTimeout = next.ApprovalWait.String()
	s.DefaultApprovalMode = next.Mode
	s.DefaultSessionCost = next.SessionCost
	err = s.saveOrRevertLocked(func() {
		s.ApprovalTimeout = previousTimeout
		s.DefaultApprovalMode = previousMode
		s.DefaultSessionCost = previousCost
	})
	if err != nil {
		return ExecutionDefaults{}, err
	}
	return next, nil
}

// SetExecutionDefaults replaces the daemon-wide defaults with defaults and saves them.
func (s *State) SetExecutionDefaults(defaults ExecutionDefaults) error {
	_, err := s.ChangeExecutionDefaults(func(ExecutionDefaults) (ExecutionDefaults, error) {
		return defaults, nil
	})
	return err
}

func (s *State) executionDefaultsLocked() ExecutionDefaults {
	return ExecutionDefaults{
		ApprovalWait: s.approvalWaitLocked(),
		Mode:         s.DefaultApprovalMode,
		SessionCost:  s.DefaultSessionCost,
	}
}

func (s *State) revalidateExecutionDefaults() {
	s.revalidateMode()
	s.revalidateApprovalTimeout()
	s.revalidateSessionCost()
}

func (s *State) revalidateMode() {
	if s.DefaultApprovalMode == "" {
		return
	}
	if _, ok := approval.ParseMode(s.DefaultApprovalMode); ok {
		return
	}
	s.logger().Warn("stored default approval mode is unknown, falling back to ask", "mode", s.DefaultApprovalMode)
	s.DefaultApprovalMode = ""
}

func (s *State) revalidateApprovalTimeout() {
	if s.ApprovalTimeout == "" {
		return
	}
	wait, err := time.ParseDuration(s.ApprovalTimeout)
	if err != nil {
		s.logger().Warn("stored approval wait is not a duration, falling back to the default", "wait", s.ApprovalTimeout, "err", err)
		s.ApprovalTimeout = ""
		return
	}
	bounded := min(max(wait, MinApprovalWait), MaxApprovalWait)
	if bounded == wait {
		return
	}
	s.logger().Warn("stored approval wait is out of bounds, clamped to the accepted range", "wait", s.ApprovalTimeout, "clamped", bounded.String(), "min", MinApprovalWait.String(), "max", MaxApprovalWait.String())
	s.ApprovalTimeout = bounded.String()
}

func (s *State) revalidateSessionCost() {
	bounded := min(max(s.DefaultSessionCost, 0), MaxSessionCost)
	if bounded == s.DefaultSessionCost {
		return
	}
	s.logger().Warn("stored default session cost is out of bounds, clamped to the accepted range", "cost", s.DefaultSessionCost, "clamped", bounded, "max", MaxSessionCost)
	s.DefaultSessionCost = bounded
}
