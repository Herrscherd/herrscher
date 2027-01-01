package approval

import "strconv"

// LockedRuleError refuses to remove a rule the configuration locks.
type LockedRuleError struct {
	Rule string
}

func (e *LockedRuleError) Error() string {
	return "locked rule: " + e.Rule
}

// MalformedRuleError reports a text that does not read as a rule. Detail says what it lacks.
type MalformedRuleError struct {
	Rule   string
	Detail string
}

func (e *MalformedRuleError) Error() string {
	return "malformed rule " + strconv.Quote(e.Rule) + ": " + e.Detail
}

// UnknownDecisionError reports a rule that starts with a word that is no decision.
type UnknownDecisionError struct {
	Decision string
	Rule     string
}

func (e *UnknownDecisionError) Error() string {
	return "unknown decision " + strconv.Quote(e.Decision) + " in rule " + strconv.Quote(e.Rule)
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
