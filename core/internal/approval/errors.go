package approval

import "strconv"

// LockedRuleError refuses to remove a rule the configuration locks.
type LockedRuleError struct {
	Rule string
}

func (e *LockedRuleError) Error() string {
	return "locked rule: " + e.Rule
}

// UnknownRuleError reports a rule that stands nowhere, so that nothing removes it.
type UnknownRuleError struct {
	Rule string
}

func (e *UnknownRuleError) Error() string {
	return "no such rule: " + e.Rule
}

// UnknownSessionError reports a session that is not there to be bound by a rule.
type UnknownSessionError struct {
	Session string
}

func (e *UnknownSessionError) Error() string {
	return "no session " + strconv.Quote(e.Session)
}
