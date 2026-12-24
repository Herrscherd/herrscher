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
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectionFamily struct {
	messages  *clitext.Messages
	lang      languageSource
	store     *state.State
	directory *connection.Directory
	relay     *relayHub
	sessions  *sessionTable
	secrets   secretSource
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
		Log:      connection.NewLog(rights, relayJournal{relay: f.relay}),
		Messages: f.messages,
		Language: f.lang,
		Secret:   func() (string, error) { return f.secrets.read(f.messages, f.lang()) },
		Move: func(ctx context.Context, connID, target string) (string, error) {
			return moveConnection(ctx, f.messages, f.lang(), f.store, f.relay, connID, target)
		},
		Request: func(ctx context.Context, connID, access string) (string, error) {
			return requestConnection(ctx, f.messages, f.lang(), f.store, f.directory, f.sessions, connID, access)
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
	owner, err := isOwner(principal, c.store)
	if err != nil {
		return connection.Caller{}, err
	}
	operator, err := isOperatorPrincipal(c.store, principal)
	if err != nil {
		return connection.Caller{}, err
	}
	return connection.Caller{Person: personOf(c.store, principal), Session: principal.Session, Owner: owner, Operator: operator}, nil
}

func (c connectionCallers) Author(ctx context.Context) (string, error) {
	return requiredPersonOf(c.store, authz.PrincipalFrom(ctx))
}

func (c connectionCallers) Known(person string) bool {
	_, found := c.store.FindPerson(person)
	return found
}

func (c connectionCallers) PersonOfSession(session string) string {
	return c.store.PersonOfSession(session)
}

type relayJournal struct {
	relay *relayHub
}

func (j relayJournal) Read(connID string, limit int) ([]connection.Record, int, error) {
	journal := j.relay.journalOf()
	if journal == nil {
		return nil, 0, nil
	}
	calls, skipped, err := journal.Read(connID, limit)
	if err != nil {
		return nil, 0, err
	}
	records := make([]connection.Record, 0, len(calls))
	for _, call := range calls {
		records = append(records, connection.Record(call))
	}
	return records, skipped, nil
}

func (j relayJournal) HasCalls(connID string) (bool, error) {
	journal := j.relay.journalOf()
	if journal == nil {
		return false, nil
	}
	return journal.HasCalls(connID)
}

func (j relayJournal) SkippedLines(connID string) (int, error) {
	journal := j.relay.journalOf()
	if journal == nil {
		return 0, nil
	}
	return journal.SkippedLines(connID)
}
