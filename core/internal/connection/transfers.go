package connection

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrMoveRight reports a caller who may not give the connection they name to an organisation.
var ErrMoveRight = localized.NewSentinel(clitext.HostFaultConnectionMove, "herrscher: moving a connection needs its owner, or an admin of the organisation that owns it: a share never moves one")

// Recipients are the organisations a connection can be given to. Named reads the owner a target designates, Admits refuses a caller who may not add a connection to that owner, and Receive gives it the connection.
type Recipients interface {
	Named(target string) (string, error)
	Admits(ctx context.Context, owner string) error
	Receive(connID, owner string) error
}

// TransfersNeeds is what the transfer of connections is built from.
type TransfersNeeds struct {
	Messages   *clitext.Messages
	Rights     *Rights
	Recipients Recipients
	Leases     Leases
}

// Transfers lets the owner of a connection give it to an organisation.
type Transfers struct {
	needs TransfersNeeds
}

// NewTransfers builds the transfers over what they need.
func NewTransfers(needs TransfersNeeds) *Transfers {
	return &Transfers{needs: needs}
}

// Transfer gives the connection to the organisation target names, ends its leases and returns its new owner.
func (t *Transfers) Transfer(ctx context.Context, connID, target string) (string, error) {
	owner, err := t.needs.Recipients.Named(target)
	if err != nil {
		return "", err
	}
	if refused := t.needs.Rights.requireMove(ctx, connID); refused != nil {
		return "", refused
	}
	if refused := t.needs.Recipients.Admits(ctx, owner); refused != nil {
		return "", refused
	}
	if failed := t.needs.Recipients.Receive(connID, owner); failed != nil {
		return "", Explain(t.needs.Messages, failed, connID)
	}
	t.needs.Leases.RevokeConnection(connID)
	return owner, nil
}
