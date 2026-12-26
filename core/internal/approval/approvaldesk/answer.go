// Package approvaldesk holds the tool calls that wait for a person, hands each
// one its answer, and keeps the answers given for longer than one call.
package approvaldesk

import "github.com/Herrscherd/herrscher/core/internal/approval"

// Scope is how far an answer reaches.
type Scope uint8

const (
	// Once allows the one request.
	Once Scope = iota + 1
	// ForSession allows the same request until its session stops.
	ForSession
	// Always allows the same request in every session.
	Always
	// Refused denies the one request.
	Refused
)

// Scopes lists every scope, in the order a person is offered them.
func Scopes() []Scope {
	return []Scope{Once, ForSession, Always, Refused}
}

// Answer is what a person replied to a request. Reason is their own words, and may be empty.
type Answer struct {
	Scope  Scope
	Reason string
	Remote bool
}

// Decision returns the decision the answer stands for.
func (a Answer) Decision() approval.Decision {
	if a.Scope == Refused {
		return approval.Deny
	}
	return approval.Allow
}

// Outcome is how a request stopped waiting.
type Outcome uint8

const (
	// Allowed is a request that a person allowed.
	Allowed Outcome = iota + 1
	// Denied is a request that a person denied.
	Denied
	// Expired is a request that nobody answered in time.
	Expired
	// Ended is a request whose turn stopped first.
	Ended
)
