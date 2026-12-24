package connection

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Use is what a session asks of the directory: the person it runs for, the kind of backend, and the connection it is already bound to, when there is one.
type Use struct {
	Person     string
	Vendor     string
	Connection string
}

// Bind returns the connection a session runs on and records its use: the one it is bound to, or else the one its person holds. The identifier is empty when that person holds none.
func (d *Directory) Bind(use Use, now time.Time) (string, error) {
	entries, err := d.Entries()
	if err != nil {
		return "", err
	}
	live := IDsOf(entries)
	connID := use.Connection
	if connID == "" {
		connID = Choose(d.needs.Ledger, use.Person, use.Vendor, live)
	}
	if connID == "" {
		return "", nil
	}
	if !live[connID] {
		return "", Explain(d.needs.Messages, ErrUnknown, connID)
	}
	if err := d.needs.Ledger.TouchConnection(connID, use.Vendor, live, now); err != nil {
		return "", err
	}
	return connID, nil
}

// Admit refuses a connection a session of the vendor cannot be created on: an unknown one, one of another vendor, a subscription, or a declared one that holds no token.
func (d *Directory) Admit(ctx context.Context, vendor, connID string) error {
	entries, err := d.Entries()
	if err != nil {
		return err
	}
	entry, found := Find(entries, connID)
	if !found {
		return Explain(d.needs.Messages, ErrUnknown, connID)
	}
	if entry.Type != vendor {
		return d.needs.Messages.CausedFailure(i18n.English, nil, clitext.ConnectionVendor, map[string]any{clitext.ParamName: connID, clitext.ParamVendor: vendor})
	}
	if entry.Source == SourceAccount || d.needs.Ledger.ConnectionSubscription(connID) {
		return d.needs.Messages.CausedFailure(i18n.English, nil, clitext.ConnectionNotKey, map[string]any{clitext.ParamName: connID})
	}
	if entry.Source == SourceDeclared {
		return d.admitToken(ctx, connID)
	}
	return nil
}

func (d *Directory) admitToken(ctx context.Context, connID string) error {
	_, held, err := d.needs.Tokens.Load(ctx, connID)
	if err != nil {
		return d.needs.Messages.CausedFailure(i18n.English, err, clitext.AccountTokenRead, nil)
	}
	if !held {
		return d.needs.Messages.CausedFailure(i18n.English, nil, clitext.ConnectionNoToken, map[string]any{clitext.ParamName: connID})
	}
	return nil
}
