package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

type connectionFamily struct {
	messages  *clitext.Messages
	lang      languageSource
	store     *state.State
	directory *connection.Directory
	relay     *relay.Hub
	access    *connection.Access
	secrets   vaultcmd.Console
	tokens    connection.Tokens
}

func mountConnectionFamily(reg *cli.Registry, family connectionFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (f connectionFamily) node() (contracts.FamilyNode, error) {
	rights := connectionRights(f.store)
	return connectioncmd.Family(connectioncmd.Needs{
		Registry: connection.NewRegistry(connection.RegistryNeeds{
			Messages:  f.messages,
			Directory: f.directory,
			Rights:    rights,
			Ledger:    f.store,
			Leases:    f.relay,
			Tokens:    f.tokens,
			Lock:      func(ctx context.Context) (func(), error) { return lockConnectionIDs(ctx, f.store.Path()) },
		}),
		Sharing: connection.NewSharing(connection.SharingNeeds{
			Messages:  f.messages,
			Directory: f.directory,
			Rights:    rights,
			Ledger:    f.store,
			Leases:    f.relay,
			Clock:     time.Now,
		}),
		Access:   f.access,
		Log:      connection.NewLog(rights, relay.NewCalls(f.relay)),
		Messages: f.messages,
		Language: f.lang,
		Secret:   func() (string, error) { return f.secrets.Read(f.messages, f.lang()) },
		Move: func(ctx context.Context, connID, target string) (string, error) {
			return moveConnection(ctx, f.messages, f.lang(), f.store, f.relay, connID, target)
		},
	})
}

func connectionRights(store *state.State) *connection.Rights {
	return connection.NewRights(store, connectionCallers{store: store})
}

type connectionCallers struct {
	store *state.State
}

func (c connectionCallers) Caller(ctx context.Context) (connection.Caller, error) {
	principal := authz.PrincipalFrom(ctx)
	owner, err := accessview.Of(c.store).Owns(principal)
	if err != nil {
		return connection.Caller{}, err
	}
	operator, err := accessview.Of(c.store).Operates(principal)
	if err != nil {
		return connection.Caller{}, err
	}
	return connection.Caller{Person: accessview.Of(c.store).Acting(principal), Session: principal.Session, Owner: owner, Operator: operator}, nil
}

func (c connectionCallers) Author(ctx context.Context) (string, error) {
	return accessview.Of(c.store).Required(authz.PrincipalFrom(ctx))
}

func (c connectionCallers) Known(person string) bool {
	_, found := c.store.FindPerson(person)
	return found
}

func (c connectionCallers) PersonOfSession(session string) string {
	return c.store.PersonOfSession(session)
}
