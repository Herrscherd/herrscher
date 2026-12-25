package host

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	oauthTestServer    = "nettle"
	headerOwnerSession = "owner-session"
	testRequestTimeout = 10 * time.Second
)

type headerFixture struct {
	store  *state.State
	keeper *mcpregistry.Keeper
}

func oauthProviderServing(t *testing.T, accepted string) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+accepted {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server
}

func newHeaderFixture(t *testing.T, provider *httptest.Server) headerFixture {
	t.Helper()
	useVaultState(t)
	dir := vault.DefaultDir()
	tokens := oauthflow.Tokens{AccessToken: "AT-owner", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), mcpregistry.OAuthSlot(oauthTestServer), tokens); err != nil {
		t.Fatalf("Save tokens: %v", err)
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Name: headerOwnerSession, ChannelID: "c-owner", Vendor: backendfixture.Kind, Person: authz.LocalPersonID}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	server := mcp.Record{
		Name:      oauthTestServer,
		Transport: "http",
		URL:       provider.URL + "/mcp",
		Status:    mcp.StatusConnected,
		Owner:     authz.LocalPersonID,
		OAuth: &mcp.OAuth{
			AuthURL:  provider.URL + "/authorize",
			TokenURL: provider.URL + "/token",
			ClientID: "client-1",
			Resource: provider.URL + "/mcp",
		},
	}
	if err := store.AddMCPServers([]mcp.Record{server}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	client := provider.Client()
	client.Timeout = testRequestTimeout
	return headerFixture{store: store, keeper: mcpregistry.NewKeeperWithClient(dir, client)}
}
