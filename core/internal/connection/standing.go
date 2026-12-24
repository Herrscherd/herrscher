package connection

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrNotShared reports a person who holds nothing on the connection they want to use.
var ErrNotShared = localized.NewSentinel(clitext.HostFaultConnectionNotShared, "herrscher: the connection is not shared with this person: its owner shares it with `herrscher connection share`")

// Hold is the use of a connection by a person, at the level it was given at.
type Hold struct {
	Level contracts.Level

	still  func() bool
	refund func() error
}

// Still reports whether the person can still use the connection as they did when the hold was given.
func (h Hold) Still() bool {
	return h.still != nil && h.still()
}

// Refund gives back what the hold cost, for a hold that was never put to use.
func (h Hold) Refund() error {
	if h.refund == nil {
		return nil
	}
	return h.refund()
}

// StandingLedger knows the right of each person on a connection, and records that a share was used.
type StandingLedger interface {
	RightOn(connID, person string) Right
	TouchShare(shareID string, now time.Time) error
}

// Standing gives a person the use of the connections they own, belong to or are shared. It asks nobody.
type Standing struct {
	ledger StandingLedger
	clock  func() time.Time
}

// NewStanding builds the standing over what each person holds.
func NewStanding(ledger StandingLedger, clock func() time.Time) *Standing {
	return &Standing{ledger: ledger, clock: clock}
}

// Hold gives a person the use of a connection at the level they hold on it, whatever the level that was wanted. It fails with ErrNotShared when they hold none.
func (s *Standing) Hold(_ context.Context, connID, person string, _ contracts.Level) (Hold, error) {
	right := s.ledger.RightOn(connID, person)
	level, held := right.Level()
	if !held {
		return Hold{}, ErrNotShared
	}
	if right.ThroughShare() {
		if err := s.ledger.TouchShare(right.Share.ID, s.clock()); err != nil {
			return Hold{}, err
		}
	}
	return Hold{Level: level, still: func() bool {
		current, kept := s.ledger.RightOn(connID, person).Level()
		return kept && current == level
	}}, nil
}
