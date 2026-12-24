package state

import (
	"maps"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// RuleRecord is where a daemon-wide rule came from and when it was added.
type RuleRecord struct {
	Origin approval.Origin `json:"origin"`
	Added  time.Time       `json:"added"`
}

// ApprovalRules returns the daemon-wide rules in order, each with its origin
// and date. A rule stored without a record reads as manual with no date.
func (s *State) ApprovalRules() []approval.StandingRule {
	s.mu.Lock()
	defer s.mu.Unlock()
	standing := make([]approval.StandingRule, 0, len(s.Approvals))
	for _, rule := range s.Approvals {
		stood := approval.StandingRule{Rule: rule, Origin: approval.OriginManual}
		if record, ok := s.ApprovalRecords[rule]; ok {
			stood.Origin, stood.Added = record.Origin, record.Added
		}
		standing = append(standing, stood)
	}
	return standing
}

// AddApprovalRule appends a rendered rule, ignoring one already present,
// records its origin and the current time, and persists. The caller parses
// first: this stores text it was told is valid.
func (s *State) AddApprovalRule(rendered string, origin approval.Origin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.Approvals, rendered) {
		return nil
	}
	previous, previousRecords := slices.Clone(s.Approvals), maps.Clone(s.ApprovalRecords)
	s.Approvals = append(s.Approvals, rendered)
	if s.ApprovalRecords == nil {
		s.ApprovalRecords = make(map[string]RuleRecord)
	}
	s.ApprovalRecords[rendered] = RuleRecord{Origin: origin, Added: time.Now().UTC()}
	return s.saveOrRevertLocked(func() { s.Approvals, s.ApprovalRecords = previous, previousRecords })
}

// RemoveApprovalRule drops a rendered rule, reporting whether it was there.
func (s *State) RemoveApprovalRule(rendered string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.Index(s.Approvals, rendered)
	if idx < 0 {
		return false, nil
	}
	previous, previousRecords := slices.Clone(s.Approvals), maps.Clone(s.ApprovalRecords)
	s.Approvals = slices.Delete(slices.Clone(s.Approvals), idx, idx+1)
	delete(s.ApprovalRecords, rendered)
	return true, s.saveOrRevertLocked(func() { s.Approvals, s.ApprovalRecords = previous, previousRecords })
}

// DefaultApprovalWait is how long a pending request waits for a human before it
// is refused. Long enough to walk back to a keyboard, short enough that a
// scheduled turn firing at 3am is not still holding a session at breakfast.
//
// Exported so the broker that does the waiting falls back to the same number
// this file returns, instead of keeping a second copy of it that could drift.
const DefaultApprovalWait = 5 * time.Minute

// ApprovalWait is the configured wait, or DefaultApprovalWait when none usable is stored.
func (s *State) ApprovalWait() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.approvalWaitLocked()
}

func (s *State) approvalWaitLocked() time.Duration {
	if s.ApprovalTimeout == "" {
		return DefaultApprovalWait
	}
	timeout, err := time.ParseDuration(s.ApprovalTimeout)
	if err != nil || timeout <= 0 {
		return DefaultApprovalWait
	}
	return timeout
}
