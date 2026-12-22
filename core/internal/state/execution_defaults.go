package state

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const (
	// MinApprovalWait is the shortest answer wait the daemon defaults accept.
	MinApprovalWait = time.Minute
	// MaxSessionCost is the largest default session cost cap the daemon accepts.
	MaxSessionCost = 1000.0
	// LearnedSkillsOn is the daemon-wide learned-skills value that lets the agent write its skills.
	LearnedSkillsOn = "on"
	// LearnedSkillsOff is the daemon-wide learned-skills value that keeps the agent from writing skills.
	LearnedSkillsOff = "off"
	// MaxDayCost is the largest daemon-wide spend cap over a rolling day the daemon accepts.
	MaxDayCost = 10000.0
)

// ExecutionDefaults holds the daemon-wide approval wait, approval mode, session cost cap, day cost cap, sub-agent switch and subscription switch applied to sessions that do not set their own. Zero DayCost means no day cap; Subagents and Subscriptions are on by default.
type ExecutionDefaults struct {
	ApprovalWait  time.Duration
	Mode          string
	SessionCost   float64
	DayCost       float64
	Subagents     bool
	Subscriptions bool
	LearnedSkills string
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
	previous := s.storedExecutionDefaults()
	s.ApprovalTimeout = next.ApprovalWait.String()
	s.DefaultApprovalMode = next.Mode
	s.DefaultSessionCost = next.SessionCost
	s.DefaultDayCost = next.DayCost
	s.SubagentsOff = !next.Subagents
	s.SubscriptionsOff = !next.Subscriptions
	s.LearnedSkills = next.LearnedSkills
	err = s.saveOrRevertLocked(func() {
		s.restoreExecutionDefaults(previous)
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

type storedDefaults struct {
	timeout, mode                  string
	sessionCost, dayCost           float64
	subagentsOff, subscriptionsOff bool
	learnedSkills                  string
}

func (s *State) storedExecutionDefaults() storedDefaults {
	return storedDefaults{
		timeout:          s.ApprovalTimeout,
		mode:             s.DefaultApprovalMode,
		sessionCost:      s.DefaultSessionCost,
		dayCost:          s.DefaultDayCost,
		subagentsOff:     s.SubagentsOff,
		subscriptionsOff: s.SubscriptionsOff,
		learnedSkills:    s.LearnedSkills,
	}
}

func (s *State) restoreExecutionDefaults(previous storedDefaults) {
	s.ApprovalTimeout = previous.timeout
	s.DefaultApprovalMode = previous.mode
	s.DefaultSessionCost = previous.sessionCost
	s.DefaultDayCost = previous.dayCost
	s.SubagentsOff = previous.subagentsOff
	s.SubscriptionsOff = previous.subscriptionsOff
	s.LearnedSkills = previous.learnedSkills
}

func (s *State) executionDefaultsLocked() ExecutionDefaults {
	return ExecutionDefaults{
		ApprovalWait:  s.approvalWaitLocked(),
		Mode:          s.DefaultApprovalMode,
		SessionCost:   s.DefaultSessionCost,
		DayCost:       s.DefaultDayCost,
		Subagents:     !s.SubagentsOff,
		Subscriptions: !s.SubscriptionsOff,
		LearnedSkills: s.LearnedSkills,
	}
}

func (s *State) revalidateExecutionDefaults() {
	s.revalidateMode()
	s.revalidateApprovalTimeout()
	s.revalidateSessionCost()
	s.revalidateDayCost()
	s.revalidateLearnedSkills()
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

func (s *State) revalidateDayCost() {
	bounded := min(max(s.DefaultDayCost, 0), MaxDayCost)
	if bounded == s.DefaultDayCost {
		return
	}
	s.logger().Warn("stored default day cost is out of bounds, clamped to the accepted range", "cost", s.DefaultDayCost, "clamped", bounded, "max", MaxDayCost)
	s.DefaultDayCost = bounded
}

func (s *State) revalidateLearnedSkills() {
	switch s.LearnedSkills {
	case "", LearnedSkillsOn, LearnedSkillsOff:
		return
	}
	s.logger().Warn("stored learned-skills default is unknown, falling back to the plugin default", "value", s.LearnedSkills)
	s.LearnedSkills = ""
}
