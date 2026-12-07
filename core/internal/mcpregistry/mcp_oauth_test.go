package mcpregistry

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func oauthRecord(name string) state.MCPServer {
	return state.MCPServer{
		Name:      name,
		Transport: "http",
		URL:       "https://mcp.example.test/mcp",
		Status:    state.MCPConnected,
		OAuth: &state.MCPOAuth{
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
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("notion"), tokens); err != nil {
		t.Fatalf("Save: %v", err)
	}
	server, err := Resolve(t.Context(), oauthRecord("notion"), NewKeeper(dir))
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
	if err := store.AddMCPServers([]state.MCPServer{oauthRecord("notion")}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	servers, err := Servers(t.Context(), store, NewKeeper(t.TempDir()), Scope{})
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	if len(servers) != 0 {
		t.Fatalf("servers = %v, want the expired one left out", servers)
	}
	record, _ := store.FindMCPServer("notion")
	if record.Status != state.MCPPending || record.Cause != CauseOAuthExpired {
		t.Fatalf("record = %+v, want pending with cause %q", record, CauseOAuthExpired)
	}
}

func TestForgetServerRemovesTheOAuthTokens(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	dir := t.TempDir()
	store := oauthflow.VaultStore{Dir: dir}
	if err := store.Save(t.Context(), OAuthSlot("notion"), oauthflow.Tokens{AccessToken: "AT", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := ForgetServer(t.Context(), dir, "notion"); err != nil {
		t.Fatalf("ForgetServer: %v", err)
	}
	if _, err := store.Load(t.Context(), OAuthSlot("notion")); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("Load after ForgetServer = %v, want ErrNoTokens", err)
	}
}
