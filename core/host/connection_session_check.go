package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionConnectionValidator(messages *hostMessages, store *state.State, catalog connectionCatalog) func(ctx context.Context, vendor, connID string) error {
	return func(ctx context.Context, vendor, connID string) error {
		entries, err := connectionsOf(messages, catalog, store)
		if err != nil {
			return err
		}
		return admitSessionConnection(ctx, messages, store, entries, vendor, connID)
	}
}

func admitSessionConnection(ctx context.Context, messages *hostMessages, store *state.State, entries []connectionEntry, vendor, connID string) error {
	entry, found := findConnection(entries, connID)
	if !found {
		return connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if entry.Type != vendor {
		return wrapHost(messages, nil, msgConnectionVendor, map[string]any{nameParam: connID, vendorParam: vendor})
	}
	if entry.Source == connectionSourceAccount || store.ConnectionSubscription(connID) {
		return wrapHost(messages, nil, msgConnectionNotKey, map[string]any{nameParam: connID})
	}
	if entry.Source == connectionSourceDeclared {
		_, held, err := defaultConnectionTokens().load(ctx, connID)
		if err != nil {
			return wrapHost(messages, err, msgAccountTokenRead, nil)
		}
		if !held {
			return wrapHost(messages, nil, msgConnectionNoToken, map[string]any{nameParam: connID})
		}
	}
	return nil
}
