package connection

import (
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/declaration"
)

// The places a connection can come from.
const (
	SourceAccount   = "account"
	SourceProvider  = "provider"
	SourceConnector = "connector"
	SourceDeclared  = "declared"
)

// Entry is one connection the daemon can use.
type Entry struct {
	ID     string
	Type   string
	Source string
}

// Ledger is what the daemon remembers about connections, and what each person may do on them.
type Ledger interface {
	Holdings

	TouchConnection(connID, connectionType string, live map[string]bool, now time.Time) error
	ConnectionSubscription(connID string) bool
}

// Needs is what a directory is built from. Accounts, Keys and Families are read on every listing, so a change shows without a restart.
type Needs struct {
	Messages *clitext.Messages
	Ledger   Ledger
	Tokens   Tokens
	Accounts func() ([]accounts.Profile, error)
	Keys     func() (*config.KeysConfig, error)
	PartDir  string
	Families func() []string
}

// Directory lists the connections the daemon can use, and picks the one a session runs on.
type Directory struct {
	needs Needs
}

// New builds the directory over what it needs.
func New(needs Needs) *Directory {
	return &Directory{needs: needs}
}

// ProviderID is the identifier of the connection that stands for a provider of the key pool.
func ProviderID(provider string) string {
	return ID(SourceProvider, provider)
}

// DeclaredTypes lists the kinds of backend a connection can be declared for.
func DeclaredTypes() []string {
	return declaration.Kinds(func(decl *contracts.BackendDeclaration) bool { return decl.Gateway.BaseURLEnv != "" })
}

// Declarable reports whether a connection of the given type can be declared here.
func (d *Directory) Declarable(connectionType string) bool {
	return slices.Contains(DeclaredTypes(), connectionType) || slices.Contains(d.needs.Families(), connectionType)
}

// Entries lists every connection, those found in the stores and those declared by hand, sorted by identifier.
func (d *Directory) Entries() ([]Entry, error) {
	entries, err := d.Found()
	if err != nil {
		return nil, err
	}
	for _, mark := range d.needs.Ledger.SnapshotConnectionMarks() {
		if mark.Declared {
			entries = append(entries, Entry{ID: mark.ID, Type: mark.Type, Source: SourceDeclared})
		}
	}
	slices.SortStableFunc(entries, func(left, right Entry) int { return strings.Compare(left.ID, right.ID) })
	return entries, nil
}

// Found lists the connections that exist through an account, a provider of the key pool or a connector, and that nobody declares.
func (d *Directory) Found() ([]Entry, error) {
	entries, err := d.accountEntries()
	if err != nil {
		return nil, err
	}
	providers, err := d.providerEntries()
	if err != nil {
		return nil, err
	}
	hosted, err := d.connectorEntries()
	if err != nil {
		return nil, err
	}
	return slices.Concat(entries, providers, hosted), nil
}

// FoundIDs is the set of identifiers Found lists, in the form a store checks a change against.
func (d *Directory) FoundIDs() (map[string]bool, error) {
	entries, err := d.Found()
	if err != nil {
		return nil, err
	}
	return IDsOf(entries), nil
}

// IDsOf is the set of identifiers of the entries.
func IDsOf(entries []Entry) map[string]bool {
	ids := make(map[string]bool, len(entries))
	for _, entry := range entries {
		ids[entry.ID] = true
	}
	return ids
}

// Find returns the entry of the given identifier, and whether there is one.
func Find(entries []Entry, connID string) (Entry, bool) {
	idx := slices.IndexFunc(entries, func(entry Entry) bool { return entry.ID == connID })
	if idx < 0 {
		return Entry{}, false
	}
	return entries[idx], true
}

func (d *Directory) accountEntries() ([]Entry, error) {
	profiles, err := d.needs.Accounts()
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(profiles))
	for _, profile := range profiles {
		entries = append(entries, Entry{ID: ID(profile.Vendor, profile.Name), Type: profile.Vendor, Source: SourceAccount})
	}
	return entries, nil
}

func (d *Directory) providerEntries() ([]Entry, error) {
	keys, err := d.needs.Keys()
	if err != nil {
		return nil, err
	}
	if !keys.ProxyEnabled() {
		return nil, nil
	}
	var entries []Entry
	for _, kind := range DeclaredTypes() {
		gateway, declared := declaration.Gateway(kind)
		if !declared || gateway.Provider == "" {
			continue
		}
		if _, configured := keys.Providers[gateway.Provider]; configured {
			entries = append(entries, Entry{ID: ProviderID(gateway.Provider), Type: kind, Source: SourceProvider})
		}
	}
	return entries, nil
}

func (d *Directory) connectorEntries() ([]Entry, error) {
	var entries []Entry
	for _, family := range d.needs.Families() {
		instances, err := connectors.Open(d.needs.PartDir, family).Load()
		if err != nil {
			return nil, d.needs.Messages.CausedFailure(i18n.English, err, clitext.ConnectionConnectorsUnreadable, map[string]any{"Family": family})
		}
		for _, instance := range instances {
			entries = append(entries, Entry{ID: ID(family, instance.Name), Type: family, Source: SourceConnector})
		}
	}
	return entries, nil
}
