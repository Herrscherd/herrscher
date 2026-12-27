package postureview

// TroubleKind says which part of a posture could not be read.
type TroubleKind int

const (
	// TroubleLockedRule reports a rule locked by the configuration that means nothing.
	TroubleLockedRule TroubleKind = iota + 1
	// TroubleStoredRule reports a stored rule that means nothing.
	TroubleStoredRule
	// TroubleAgentFile reports the rules file of an agent that cannot be opened.
	TroubleAgentFile
	// TroubleAgentRule reports a line of the rules file of an agent that means nothing.
	TroubleAgentRule
)

// Trouble is what was left out of a posture, and why. Rule is set for a rule, Path for the file of an agent.
type Trouble struct {
	Kind  TroubleKind
	Rule  string
	Path  string
	Cause error
}
