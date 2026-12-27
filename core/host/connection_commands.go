package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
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
	rights := connectionview.Rights(f.store)
	return connectioncmd.Family(connectioncmd.Needs{
		Registry: connection.NewRegistry(connection.RegistryNeeds{
			Messages:  f.messages,
			Directory: f.directory,
			Rights:    rights,
			Ledger:    f.store,
			Leases:    f.relay,
			Tokens:    f.tokens,
			Lock:      func(ctx context.Context) (func(), error) { return connectionview.LockIDs(ctx, f.store.Path()) },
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
		Transfers: connection.NewTransfers(connection.TransfersNeeds{
			Messages: f.messages,
			Rights:   rights,
			Recipients: organisation.NewRecipients(organisation.RecipientsNeeds{
				Messages: f.messages,
				Holdings: f.store,
				Acting:   func(ctx context.Context) (string, error) { return actingPerson(ctx, f.messages, f.store) },
			}),
			Leases: f.relay,
		}),
	})
}
