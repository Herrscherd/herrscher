// Package launchenv gives a session about to start the environment that carries its credentials, and holds what lends them.
package launchenv

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const leaseTTL = 24 * time.Hour

// Needs is what giving a session its credentials asks of the host.
type Needs struct {
	Messages *clitext.Messages
	Profiles func() (accounts.Store, error)
	Tokens   connection.Tokens
	Keys     *keyproxy.Proxy
	Holder   Holder
	Gateway  func() (contracts.GatewayCreds, error)
}

// Holder gives a person the use of a connection at the level wanted.
type Holder interface {
	Hold(ctx context.Context, connID, person string, level contracts.Level) (connection.Hold, error)
}

// Launch is the session about to start: the account or the connection it runs on, and the person it serves.
type Launch struct {
	Account    string
	Connection string
	Session    string
	Person     string
}

// Environment gives the credentials of one launch. It asks for the use of the connection once.
type Environment struct {
	needs   Needs
	launch  Launch
	held    bool
	hold    connection.Hold
	holdErr error
}

// New prepares the credentials of a launch, and asks nobody yet.
func New(needs Needs, launch Launch) *Environment {
	return &Environment{needs: needs, launch: launch}
}

// Access is the variables a backend receives, and the lease behind them.
type Access struct {
	Env     map[string]string
	release func()
}

// Release ends the lease behind the variables. It is harmless on an access that leases nothing, and when called again.
func (a Access) Release() {
	if a.release != nil {
		a.release()
	}
}

// Session gives the credentials of a session on a backend: those of the model gateway when the model is routed there, else the token of its connection, else the ones of its account.
func (e *Environment) Session(ctx context.Context, vendor string, routed Access) (Access, error) {
	if len(routed.Env) > 0 {
		return routed, nil
	}
	access, found, err := e.connectionToken(ctx, vendor)
	if found || err != nil {
		return access, err
	}
	return e.accountProfile(ctx, vendor)
}

// Refund gives back what the use of the connection cost, for a launch that failed.
func (e *Environment) Refund() error {
	return e.hold.Refund()
}

func (e *Environment) lease(connID string, level contracts.Level) keyproxy.Lease {
	return keyproxy.Lease{Connection: connID, Session: e.launch.Session, Person: e.launch.Person, Level: level, TTL: leaseTTL}
}
