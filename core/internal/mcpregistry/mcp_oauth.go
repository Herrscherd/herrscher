package mcpregistry

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	oauthSlotPrefix = "mcp-oauth."
	oauthTimeout    = 30 * time.Second
	launchBudget    = 3 * time.Second
	unavailableHold = 30 * time.Second
)

// CauseOAuthExpired is the cause of an OAuth MCP server whose sign in must be done again.
const CauseOAuthExpired = "oauth_expired"

// CauseOAuthUnavailable is the cause of an OAuth MCP server whose provider could not answer the token request.
const CauseOAuthUnavailable = "oauth_unavailable"

type valueReader func(ctx context.Context, dir string, names []string) (map[string]string, error)

// Keeper is the vault of the daemon's MCP servers with the refresher that renews their OAuth tokens, shared by everything that reads them.
type Keeper struct {
	Dir         string
	client      *http.Client
	store       oauthflow.Store
	read        valueReader
	refresher   *oauthflow.Refresher
	mu          sync.Mutex
	unavailable map[string]time.Time
}

// NewKeeper returns the keeper of the vault in dir, whose calls to the providers reach public addresses only.
func NewKeeper(dir string) *Keeper {
	return NewKeeperWithClient(dir, oauthflow.NewClient(oauthTimeout, oauthflow.PublicAddress))
}

// NewKeeperWithClient returns the keeper of the vault in dir, whose calls to the providers go through client.
func NewKeeperWithClient(dir string, client *http.Client) *Keeper {
	return newKeeper(dir, client, oauthflow.VaultStore{Dir: dir}, vault.Values)
}

func newKeeper(dir string, client *http.Client, store oauthflow.Store, read valueReader) *Keeper {
	return &Keeper{Dir: dir, client: client, store: store, read: read, refresher: oauthflow.NewRefresher(store, client)}
}

// Client returns the client of the calls the daemon makes to the providers of its OAuth MCP servers.
func (k *Keeper) Client() *http.Client {
	return k.client
}

func (k *Keeper) holdUnavailable(server string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.unavailable == nil {
		k.unavailable = make(map[string]time.Time)
	}
	k.unavailable[server] = time.Now().Add(unavailableHold)
}

func (k *Keeper) isHeldUnavailable(server string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	until, held := k.unavailable[server]
	if !held {
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	delete(k.unavailable, server)
	return false
}

func (k *Keeper) clearUnavailable(server string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.unavailable, server)
}

// SaveTokens writes the tokens of an OAuth MCP server, waiting for a renewal of the same server in flight.
func (k *Keeper) SaveTokens(ctx context.Context, server string, tokens oauthflow.Tokens) error {
	return k.refresher.Replace(ctx, OAuthSlot(server), tokens)
}

// ForgetTokens drops the tokens of an OAuth MCP server, waiting for a renewal of the same server in flight.
func (k *Keeper) ForgetTokens(ctx context.Context, server string) error {
	return k.refresher.Forget(ctx, OAuthSlot(server))
}

// OAuthSlot is the vault entry that holds the tokens of an OAuth MCP server.
func OAuthSlot(server string) string {
	return oauthSlotPrefix + server
}

func accessToken(ctx context.Context, keeper *Keeper, record state.MCPServer, force bool) (string, error) {
	endpoint := contracts.OAuthEndpoint{
		AuthURL:  record.OAuth.AuthURL,
		TokenURL: record.OAuth.TokenURL,
		ClientID: record.OAuth.ClientID,
		Scopes:   record.OAuth.Scopes,
	}
	return keeper.refresher.Renew(ctx, OAuthSlot(record.Name), endpoint, record.OAuth.Resource, force)
}

// NeedsSignIn reports whether the sign in of an OAuth MCP server must be done again.
func NeedsSignIn(err error) bool {
	return errors.Is(err, oauthflow.ErrReconnect) || errors.Is(err, oauthflow.ErrNeedsSignIn) || errors.Is(err, oauthflow.ErrNoTokens)
}

// ProviderUnavailable reports whether the provider of an OAuth MCP server could not answer, which leaves its sign in as it is.
func ProviderUnavailable(err error) bool {
	return errors.Is(err, oauthflow.ErrProviderUnavailable)
}

// AwaitsSignIn reports whether a turn must wait for the sign in of the server of record: an OAuth server marked to sign in again, the only sign in that mcp connect can repair.
func AwaitsSignIn(record state.MCPServer) bool {
	return record.OAuth != nil && record.Cause == CauseOAuthExpired && record.Status != state.MCPDisabled
}

// LacksTokens reports whether an OAuth server that is meant to serve turns has no token stored, so that its first turn must wait for the sign in.
func (k *Keeper) LacksTokens(ctx context.Context, record state.MCPServer) bool {
	if k == nil || record.OAuth == nil || record.Status == state.MCPDisabled || record.Cause == CauseOAuthUnavailable || k.isHeldUnavailable(record.Name) {
		return false
	}
	_, err := k.store.Load(ctx, OAuthSlot(record.Name))
	return errors.Is(err, oauthflow.ErrNoTokens)
}

// MarkSignInNeeded records on the server of store that its sign in must be done again.
func MarkSignInNeeded(store *state.State, name string) error {
	_, err := store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.Status, server.Cause, server.Journal = state.MCPPending, CauseOAuthExpired, ""
	})
	return err
}

func markUnavailable(store *state.State, name string) error {
	_, err := store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.Status, server.Cause, server.Journal = state.MCPFailed, CauseOAuthUnavailable, ""
	})
	return err
}

func markAvailable(store *state.State, name string) error {
	_, err := store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.Status, server.Cause = state.MCPPending, ""
	})
	return err
}
