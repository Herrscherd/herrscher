package approvaldesk

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// Cause is why a request was denied.
type Cause uint8

const (
	// ByPolicy is a rule that denies the request.
	ByPolicy Cause = iota + 1
	// ByPlanMode is a session that plans and may not act.
	ByPlanMode
	// ByPerson is a person who refused.
	ByPerson
	// ByTimeout is a request that nobody answered in time.
	ByTimeout
	// ByEndOfTurn is a turn that stopped while the request waited.
	ByEndOfTurn
	// ByFullDesk is a desk that holds as many requests as it accepts.
	ByFullDesk
	// ByFullSession is a session that waits for as many requests as it may.
	ByFullSession
)

// Denial explains a denied request. Reason goes with ByPerson, Wait with ByTimeout, Limit with ByFullDesk and ByFullSession, and Session with ByFullSession. The zero Denial denies nothing.
type Denial struct {
	Cause   Cause
	Reason  string
	Wait    time.Duration
	Limit   int
	Session string
}

func deniedByRule(mode approval.Mode) Denial {
	if mode == approval.ModePlan {
		return Denial{Cause: ByPlanMode}
	}
	return Denial{Cause: ByPolicy}
}
