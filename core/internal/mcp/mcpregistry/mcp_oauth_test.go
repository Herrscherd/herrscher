package mcpregistry

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func oauthRecord(name string) mcp.Record {
	return mcp.Record{
		Name:      name,
		Transport: "http",
		URL:       "https://mcp.example.test/mcp",
		Status:    mcp.StatusConnected,
		OAuth: &mcp.OAuth{
			AuthURL:  "https://auth.example.test/authorize",
			TokenURL: "https://auth.example.test/token",
			ClientID: "client-1",
			Resource: "https://mcp.example.test/mcp",
		},
	}
}

func TestResolveSendsTheStoredTokenAsBearer(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	dir := t.TempDir()
	tokens := oauthflow.Tokens{AccessToken: "AT-registry", RefreshToken: "RT-registry", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), tokens); err != nil {
		t.Fatalf("Save: %v", err)
	}
	server, err := resolveRecord(t.Context(), oauthRecord("nettle"), NewKeeper(dir), false)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := server.Headers["Authorization"]; got != "Bearer AT-registry" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestServersLeaveOutAnOAuthServerWithoutTokens(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]mcp.Record{oauthRecord("nettle")}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	servers, err := NewCatalog(store, NewKeeper(t.TempDir())).Servers(t.Context(), Scope{})
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	if len(servers) != 0 {
		t.Fatalf("servers = %v, want the expired one left out", servers)
	}
	record, _ := store.FindMCPServer("nettle")
	if record.Status != mcp.StatusPending || record.Cause != CauseOAuthExpired {
		t.Fatalf("record = %+v, want pending with cause %q", record, CauseOAuthExpired)
	}
}

func TestForgetServerRemovesTheOAuthTokens(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	dir := t.TempDir()
	store := oauthflow.VaultStore{Dir: dir}
	if err := store.Save(t.Context(), OAuthSlot("nettle"), oauthflow.Tokens{AccessToken: "AT", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := forgetServer(t.Context(), dir, "nettle"); err != nil {
		t.Fatalf("ForgetServer: %v", err)
	}
	if _, err := store.Load(t.Context(), OAuthSlot("nettle")); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("Load after ForgetServer = %v, want ErrNoTokens", err)
	}
}
