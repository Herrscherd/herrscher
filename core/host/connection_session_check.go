package host

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionConnectionValidator(messages *clitext.Messages, store *state.State, catalog connectionCatalog) func(ctx context.Context, vendor, connID string) error {
	return func(ctx context.Context, vendor, connID string) error {
		entries, err := connectionsOf(messages, catalog, store)
		if err != nil {
			return err
		}
		return admitSessionConnection(ctx, messages, store, entries, vendor, connID)
	}
}

func admitSessionConnection(ctx context.Context, messages *clitext.Messages, store *state.State, entries []connectionEntry, vendor, connID string) error {
	entry, found := findConnection(entries, connID)
	if !found {
		return connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if entry.Type != vendor {
		return messages.CausedFailure(i18n.English, nil, clitext.ConnectionVendor, map[string]any{clitext.ParamName: connID, clitext.ParamVendor: vendor})
	}
	if entry.Source == connectionSourceAccount || store.ConnectionSubscription(connID) {
		return messages.CausedFailure(i18n.English, nil, clitext.ConnectionNotKey, map[string]any{clitext.ParamName: connID})
	}
	if entry.Source == connectionSourceDeclared {
		_, held, err := defaultConnectionTokens().load(ctx, connID)
		if err != nil {
			return messages.CausedFailure(i18n.English, err, clitext.AccountTokenRead, nil)
		}
		if !held {
			return messages.CausedFailure(i18n.English, nil, clitext.ConnectionNoToken, map[string]any{clitext.ParamName: connID})
		}
	}
	return nil
}
