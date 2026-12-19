package host

import (
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionConnectionValidator(messages *hostMessages, store *state.State, catalog connectionCatalog) func(vendor, connID string) error {
	return func(vendor, connID string) error {
		entries, err := connectionsOf(messages, catalog, store)
		if err != nil {
			return err
		}
		return admitSessionConnection(messages, store, entries, vendor, connID)
	}
}

func admitSessionConnection(messages *hostMessages, store *state.State, entries []connectionEntry, vendor, connID string) error {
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
	return nil
}
