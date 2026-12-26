package connection

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrType reports a declared connection whose type is neither a backend nor a connector family.
	ErrType = localized.NewSentinel(clitext.HostFaultConnectionType, "herrscher: a declared connection has a type that is neither a vendor nor a connector family")
	// ErrOwner reports a connection declared for a person nobody registered.
	ErrOwner = localized.NewSentinel(clitext.StateFaultUnknownPerson, "no such person")
	// ErrManaged reports a connection that lives in another store, which alone can remove it.
	ErrManaged = localized.NewSentinel(clitext.HostFaultConnectionManaged, "herrscher: the connection is stored elsewhere: remove an account with `herrscher account remove`, a connector with the remove verb of its family, or a provider key in the configuration")
	// ErrTokenVendor reports a token given for a connection whose backend takes none.
	ErrTokenVendor = localized.NewSentinel(clitext.HostFaultConnectionAuthVendor, "herrscher: --token applies only to a connection whose backend takes a token: drop --token")
)

// DeclaredLedger keeps the connections declared by hand, and the default and the owner of each connection. The two methods that take computed check a change against the set of identifiers it returns.
type DeclaredLedger interface {
	SnapshotConnectionMarks() []Mark
	ConnectionOwner(connID string) string
	AddDeclaredConnection(connID, connectionType, owner string, makeDefault bool, computed func() (map[string]bool, error)) error
	HasDeclaredConnection(connID string) bool
	RemoveDeclaredConnection(connID string) error
	SetConnectionSubscription(connID string, subscription bool) error
	SetDefaultConnection(connID, connectionType string, computed func() (map[string]bool, error)) error
}

// TokenKeeper keeps the tokens of the declared connections. Forget accepts a connection that has none, and Open gives how to load several tokens at once.
type TokenKeeper interface {
	Store(ctx context.Context, connID, token string) error
	Forget(ctx context.Context, connID string) error
	Open(ctx context.Context) (TokenLoader, error)
}

// RegistryNeeds is what a registry is built from. Lock keeps every other process away from the identifiers of the connections until the function it returns is called.
type RegistryNeeds struct {
	Messages  *clitext.Messages
	Directory *Directory
	Rights    *Rights
	Ledger    DeclaredLedger
	Leases    Leases
	Tokens    TokenKeeper
	Lock      func(ctx context.Context) (release func(), err error)
}

// Registry declares connections, removes them, and picks the default of each owner.
type Registry struct {
	needs RegistryNeeds
}

// NewRegistry builds the registry over what it needs.
func NewRegistry(needs RegistryNeeds) *Registry {
	return &Registry{needs: needs}
}

// Declaration is a connection to declare. Ref holds its type and, after a colon, its name, which is the owner's when there is none. An empty Owner stands for the caller. Token reads the token to keep for it, and is nil when there is none to keep.
type Declaration struct {
	Ref          string
	Owner        string
	Default      bool
	Subscription bool
	Token        func() (string, error)
}

// Listed is a connection with what the daemon remembers about it. KeyStore names where its key is kept, empty when it has none. KeyHint is empty unless the caller may recognise the key.
type Listed struct {
	ID       string
	Type     string
	Owner    string
	Source   string
	Default  bool
	LastUsed *time.Time
	KeyStore string
	KeyHint  string
	Issuer   string
}

// List returns every connection, without any hint about its key.
func (r *Registry) List() ([]Listed, error) {
	entries, err := r.needs.Directory.Entries()
	if err != nil {
		return nil, err
	}
	marks := make(map[string]Mark)
	for _, mark := range r.needs.Ledger.SnapshotConnectionMarks() {
		marks[mark.ID] = mark
	}
	listed := make([]Listed, 0, len(entries))
	for _, entry := range entries {
		mark := marks[entry.ID]
		listed = append(listed, Listed{
			ID:       entry.ID,
			Type:     entry.Type,
			Owner:    r.needs.Ledger.ConnectionOwner(entry.ID),
			Source:   entry.Source,
			Default:  mark.Default,
			LastUsed: mark.LastUsed,
		})
	}
	return listed, nil
}

// Declare records the connection, with its token when there is one, and returns its identifier. A connection whose token cannot be kept is not declared.
func (r *Registry) Declare(ctx context.Context, declaration Declaration) (string, error) {
	connID, err := r.record(ctx, declaration)
	if err != nil {
		return "", err
	}
	if declaration.Token == nil {
		return connID, nil
	}
	if err = r.keepToken(ctx, connID, declaration.Token); err != nil {
		return "", r.rollback(ctx, connID, err)
	}
	return connID, nil
}

func (r *Registry) record(ctx context.Context, declaration Declaration) (string, error) {
	connectionType, name := TypeOf(declaration.Ref), NameOf(declaration.Ref)
	if !r.needs.Directory.Declarable(connectionType) {
		return "", r.failure(ErrType, clitext.ConnectionTypeUnknown, connectionType)
	}
	owner, err := r.ownerOf(ctx, declaration)
	if err != nil {
		return "", err
	}
	if name == "" {
		name = owner
	}
	if _, err = contracts.ParseProfileName(name); err != nil {
		return "", r.failure(err, clitext.ConnectionNameInvalid, name)
	}
	connID := ID(connectionType, name)
	release, err := r.needs.Lock(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	if err = r.needs.Ledger.AddDeclaredConnection(connID, connectionType, owner, declaration.Default, r.needs.Directory.FoundIDs); err != nil {
		return "", Explain(r.needs.Messages, err, connID)
	}
	if !declaration.Subscription {
		return connID, nil
	}
	if err = r.needs.Ledger.SetConnectionSubscription(connID, true); err != nil {
		return "", errors.Join(err, r.needs.Ledger.RemoveDeclaredConnection(connID))
	}
	return connID, nil
}

func (r *Registry) ownerOf(ctx context.Context, declaration Declaration) (string, error) {
	owner := declaration.Owner
	if owner == "" {
		author, err := r.needs.Rights.callers.Author(ctx)
		if err != nil {
			return "", err
		}
		owner = author
	}
	if !r.needs.Rights.callers.Known(owner) {
		return "", r.failure(ErrOwner, clitext.ConnectionUnknownOwner, owner)
	}
	return owner, nil
}

func (r *Registry) keepToken(ctx context.Context, connID string, read func() (string, error)) error {
	if _, declared := TokenOf(connID); !declared {
		return ErrTokenVendor
	}
	token, err := read()
	if err != nil {
		return err
	}
	release, err := r.needs.Lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	if !r.needs.Ledger.HasDeclaredConnection(connID) {
		return Explain(r.needs.Messages, ErrUnknown, connID)
	}
	if err = r.needs.Tokens.Store(ctx, connID, token); err != nil {
		return r.failure(err, clitext.ConnectionTokenStore, connID)
	}
	return nil
}

func (r *Registry) rollback(ctx context.Context, connID string, cause error) error {
	release, err := r.needs.Lock(ctx)
	if err != nil {
		return errors.Join(cause, err)
	}
	defer release()
	if !r.needs.Ledger.HasDeclaredConnection(connID) {
		return cause
	}
	return errors.Join(cause, r.needs.Ledger.RemoveDeclaredConnection(connID))
}

// Remove forgets a declared connection and its token, and ends its leases.
func (r *Registry) Remove(ctx context.Context, connID string) error {
	if err := r.needs.Rights.Require(ctx, connID); err != nil {
		return err
	}
	if err := r.forget(ctx, connID); err != nil {
		return err
	}
	r.needs.Leases.RevokeConnection(connID)
	return nil
}

func (r *Registry) forget(ctx context.Context, connID string) error {
	release, err := r.needs.Lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	found, err := r.needs.Directory.Found()
	if err != nil {
		return err
	}
	if _, stored := Find(found, connID); stored {
		return ErrManaged
	}
	if err = r.needs.Ledger.RemoveDeclaredConnection(connID); err != nil {
		return Explain(r.needs.Messages, err, connID)
	}
	if _, declared := TokenOf(connID); !declared {
		return nil
	}
	if err = r.needs.Tokens.Forget(ctx, connID); err != nil {
		return r.needs.Messages.CausedFailure(i18n.English, err, clitext.ConnectionTokenForget, clitext.Params{clitext.ParamName: connID, clitext.ParamEntry: VaultEntry(connID)})
	}
	return nil
}

// MakeDefault makes the connection the one its owner runs on, for its type.
func (r *Registry) MakeDefault(ctx context.Context, connID string) error {
	if err := r.needs.Rights.Require(ctx, connID); err != nil {
		return err
	}
	entries, err := r.needs.Directory.Entries()
	if err != nil {
		return err
	}
	entry, found := Find(entries, connID)
	if !found {
		return Explain(r.needs.Messages, ErrUnknown, connID)
	}
	return Explain(r.needs.Messages, r.needs.Ledger.SetDefaultConnection(connID, entry.Type, r.needs.Directory.FoundIDs), connID)
}

func (r *Registry) failure(cause error, key clitext.Key, name string) error {
	return r.needs.Messages.CausedFailure(i18n.English, cause, key, clitext.Params{clitext.ParamName: name})
}
