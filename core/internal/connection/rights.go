package connection

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrRight reports a caller who may not manage the connection they name.
	ErrRight = localized.NewSentinel(clitext.HostFaultConnectionRight, "herrscher: this verb needs the manage right on the connection: its owner, a holder of the "+contracts.LevelAdmin.String()+" level, or the super admin")
	// ErrLogRight reports a caller who may not read the log of the connection they name.
	ErrLogRight = localized.NewSentinel(clitext.HostFaultConnectionLogRight, "herrscher: reading this connection's log needs the manage right on the connection: its owner, a holder of the highest shared level, or the super admin")
)

// Caller is who asks for something, as the host knows them. Person is empty when no person stands behind them, and Session is empty for a human.
type Caller struct {
	Person   string
	Session  string
	Owner    bool
	Operator bool
}

// Callers tells who asks. Caller describes them, Author is the person whose name a change is written under and fails when there is none, Known reports whether a person exists, and PersonOfSession is the person a session runs for.
type Callers interface {
	Caller(ctx context.Context) (Caller, error)
	Author(ctx context.Context) (string, error)
	Known(person string) bool
	PersonOfSession(session string) string
}

// Rights answers whether the caller may manage a connection: the owner of the daemon manages them all, a person those they administer.
type Rights struct {
	holdings Holdings
	callers  Callers
}

// NewRights builds the rights over what each person holds.
func NewRights(holdings Holdings, callers Callers) *Rights {
	return &Rights{holdings: holdings, callers: callers}
}

// Require fails with ErrRight when the caller may not manage the connection.
func (r *Rights) Require(ctx context.Context, connID string) error {
	manages, err := r.Managed(ctx)
	if err != nil {
		return err
	}
	if !manages(connID) {
		return ErrRight
	}
	return nil
}

// Managed returns the test that tells, for this caller, the connections they manage from the others.
func (r *Rights) Managed(ctx context.Context) (func(connID string) bool, error) {
	person, permits, err := r.writer(ctx)
	if err != nil {
		return nil, err
	}
	return func(connID string) bool { return permits(r.holdings.RightOn(connID, person)) }, nil
}

// RequireRevoke fails with ErrRight when the caller may not end these leases: they manage the connection, or the session runs for them when no connection is named.
func (r *Rights) RequireRevoke(ctx context.Context, connID, session string) error {
	if connID != "" {
		return r.Require(ctx, connID)
	}
	caller, err := r.callers.Caller(ctx)
	if err != nil {
		return err
	}
	if caller.Owner || caller.Person != "" && r.callers.PersonOfSession(session) == caller.Person {
		return nil
	}
	return ErrRight
}

func (r *Rights) requireMove(ctx context.Context, connID string) error {
	caller, err := r.callers.Caller(ctx)
	if err != nil {
		return err
	}
	if caller.Owner || caller.Person != "" && r.holdings.RightOn(connID, caller.Person).Manages {
		return nil
	}
	return ErrMoveRight
}

func (r *Rights) writer(ctx context.Context) (string, func(Right) bool, error) {
	caller, err := r.callers.Caller(ctx)
	if err != nil {
		return "", nil, err
	}
	if caller.Owner {
		return "", func(Right) bool { return true }, nil
	}
	return caller.Person, func(right Right) bool { return caller.Person != "" && right.Administers() }, nil
}

func logRefusal(err error) error {
	if errors.Is(err, ErrRight) {
		return ErrLogRight
	}
	return err
}
