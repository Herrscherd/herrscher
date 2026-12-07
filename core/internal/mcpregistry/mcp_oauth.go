package mcpregistry

import (
	"context"
	"errors"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const oauthSlotPrefix = "mcp-oauth."

// CauseOAuthExpired is the cause of an OAuth MCP server whose sign in must be done again.
const CauseOAuthExpired = "oauth_expired"

var refreshers sync.Map

// OAuthSlot is the vault entry that holds the tokens of an OAuth MCP server.
func OAuthSlot(server string) string {
	return oauthSlotPrefix + server
}

func refresherOf(dir string) *oauthflow.Refresher {
	if held, found := refreshers.Load(dir); found {
		return held.(*oauthflow.Refresher)
	}
	held, _ := refreshers.LoadOrStore(dir, oauthflow.NewRefresher(oauthflow.VaultStore{Dir: dir}, nil))
	return held.(*oauthflow.Refresher)
}

func accessToken(ctx context.Context, dir string, record state.MCPServer) (string, error) {
	endpoint := contracts.OAuthEndpoint{
		AuthURL:  record.OAuth.AuthURL,
		TokenURL: record.OAuth.TokenURL,
		ClientID: record.OAuth.ClientID,
		Scopes:   record.OAuth.Scopes,
	}
	return refresherOf(dir).Renew(ctx, OAuthSlot(record.Name), endpoint, record.OAuth.Resource, false)
}

// NeedsSignIn reports whether the sign in of an OAuth MCP server must be done again.
func NeedsSignIn(err error) bool {
	return errors.Is(err, oauthflow.ErrReconnect) || errors.Is(err, oauthflow.ErrNeedsSignIn) || errors.Is(err, oauthflow.ErrNoTokens)
}

func markSignInNeeded(store *state.State, name string) error {
	_, err := store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.Status, server.Cause, server.Journal = state.MCPPending, CauseOAuthExpired, ""
	})
	return err
}
