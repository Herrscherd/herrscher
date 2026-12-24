package host

import (
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	connectionSourceAccount   = "account"
	connectionSourceProvider  = "provider"
	connectionSourceConnector = "connector"
	connectionSourceDeclared  = "declared"
	connectionProviderPrefix  = "provider:"
)

type connectionEntry struct {
	ID     string
	Type   string
	Source string
}

type connectionCatalog struct {
	configPath string
	accounts   string
	partDir    string
	families   []string
}

func connectorConnectionID(family, instance string) string {
	return family + ":" + instance
}

func (c connectionCatalog) vendorEntries(messages *clitext.Messages) ([]connectionEntry, error) {
	store, err := accountStore(messages, BackendRequest{AccountRoot: c.accounts})
	if err != nil {
		return nil, err
	}
	profiles, err := store.List()
	if err != nil {
		return nil, err
	}
	entries := make([]connectionEntry, 0, len(profiles))
	for _, profile := range profiles {
		entries = append(entries, connectionEntry{ID: profile.Vendor + ":" + profile.Name, Type: profile.Vendor, Source: connectionSourceAccount})
	}
	keys, err := c.keys()
	if err != nil {
		return nil, err
	}
	for _, vendor := range declaredConnectionKinds() {
		provider, known := providerByVendor(vendor)
		if !known || !keys.ProxyEnabled() {
			continue
		}
		if _, configured := keys.Providers[provider]; configured {
			entries = append(entries, connectionEntry{ID: connectionProviderPrefix + provider, Type: vendor, Source: connectionSourceProvider})
		}
	}
	return entries, nil
}

func declaredConnectionKinds() []string {
	return declaration.Kinds(func(decl *contracts.BackendDeclaration) bool { return decl.Gateway.BaseURLEnv != "" })
}

func (c connectionCatalog) connectorEntries(messages *clitext.Messages) ([]connectionEntry, error) {
	var entries []connectionEntry
	for _, family := range c.families {
		instances, err := connectors.Open(c.partDir, family).Load()
		if err != nil {
			return nil, messages.CausedFailure(i18n.English, err, clitext.ConnectionConnectorsUnreadable, map[string]any{"Family": family})
		}
		for _, instance := range instances {
			entries = append(entries, connectionEntry{ID: connectorConnectionID(family, instance.Name), Type: family, Source: connectionSourceConnector})
		}
	}
	return entries, nil
}

func (c connectionCatalog) entries(messages *clitext.Messages) ([]connectionEntry, error) {
	vendors, err := c.vendorEntries(messages)
	if err != nil {
		return nil, err
	}
	families, err := c.connectorEntries(messages)
	if err != nil {
		return nil, err
	}
	return append(vendors, families...), nil
}

func (c connectionCatalog) keys() (*config.KeysConfig, error) {
	cfg, err := config.Load(configPathOr(c.configPath))
	if err != nil {
		return nil, err
	}
	return cfg.Keys, nil
}

func (c connectionCatalog) liveness(messages *clitext.Messages) func() (map[string]bool, error) {
	return func() (map[string]bool, error) {
		entries, err := c.entries(messages)
		if err != nil {
			return nil, err
		}
		return liveConnections(entries), nil
	}
}

func connectionsOf(messages *clitext.Messages, catalog connectionCatalog, store *state.State) ([]connectionEntry, error) {
	entries, err := catalog.entries(messages)
	if err != nil {
		return nil, err
	}
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.Declared {
			entries = append(entries, connectionEntry{ID: mark.ID, Type: mark.Type, Source: connectionSourceDeclared})
		}
	}
	return entries, nil
}

func liveConnections(entries []connectionEntry) map[string]bool {
	live := make(map[string]bool, len(entries))
	for _, entry := range entries {
		live[entry.ID] = true
	}
	return live
}

func findConnection(entries []connectionEntry, connID string) (connectionEntry, bool) {
	idx := slices.IndexFunc(entries, func(entry connectionEntry) bool { return entry.ID == connID })
	if idx < 0 {
		return connectionEntry{}, false
	}
	return entries[idx], true
}

func sortedConnections(entries []connectionEntry) []connectionEntry {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(left, right connectionEntry) int { return strings.Compare(left.ID, right.ID) })
	return sorted
}
