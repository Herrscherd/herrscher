package mcpcmd_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

const (
	nettle         = "nettle"
	requestTimeout = 10 * time.Second
)

func answerJSON(t *testing.T, writer http.ResponseWriter, status int, payload any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(payload); err != nil {
		t.Error(err)
	}
}

func acceptingOnly(t *testing.T, accepted string) (http.Handler, *atomic.Int32) {
	t.Helper()
	renewals := new(atomic.Int32)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			renewals.Add(1)
			answerJSON(t, writer, http.StatusOK, map[string]any{"access_token": "AT-renewed", "refresh_token": "RT-renewed", "expires_in": 3600})
			return
		}
		if request.Header.Get("Authorization") != "Bearer "+accepted {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}), renewals
}

func servedBy(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	provider := httptest.NewTLSServer(handler)
	t.Cleanup(provider.Close)
	return provider
}

func clientOf(provider *httptest.Server) *http.Client {
	client := provider.Client()
	client.Timeout = requestTimeout
	return client
}

type inProcess struct {
	handler http.Handler
}

func (p inProcess) RoundTrip(request *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	served := make(chan error, 1)
	go func() {
		p.handler.ServeHTTP(recorder, request)
		served <- closeBody(request)
	}()
	select {
	case err := <-served:
		if err != nil {
			return nil, err
		}
		response := recorder.Result()
		response.Request = request
		return response, nil
	case <-request.Context().Done():
		return nil, context.Cause(request.Context())
	}
}

func closeBody(request *http.Request) error {
	if request.Body == nil {
		return nil
	}
	return request.Body.Close()
}

func signedInServer(base string) mcp.Record {
	return mcp.Record{
		Name:      nettle,
		Transport: mcp.TransportHTTP,
		URL:       base + "/mcp",
		Status:    mcp.StatusConnected,
		OAuth:     &mcp.OAuth{AuthURL: base + "/authorize", TokenURL: base + "/token", ClientID: "client-1", Resource: base + "/mcp"},
	}
}

func overPlainHTTP(base string) string {
	return "http://" + strings.TrimPrefix(base, "https://") + "/mcp"
}

func freshTokens() oauthflow.Tokens {
	return oauthflow.Tokens{AccessToken: "AT-owner", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
}

func expiredTokens() oauthflow.Tokens {
	return oauthflow.Tokens{AccessToken: "AT-expired", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Hour)}
}

func keeperThrough(t *testing.T, client *http.Client) *mcpregistry.Keeper {
	t.Helper()
	keyring.MockInit()
	return mcpregistry.NewKeeperWithClient(filepath.Join(t.TempDir(), "vault"), client)
}

func keeperHolding(t *testing.T, client *http.Client, tokens oauthflow.Tokens) *mcpregistry.Keeper {
	t.Helper()
	keeper := keeperThrough(t, client)
	if err := (oauthflow.VaultStore{Dir: keeper.Dir}).Save(t.Context(), mcpregistry.OAuthSlot(nettle), tokens); err != nil {
		t.Fatal(err)
	}
	return keeper
}

func recordingAuthorization(seen *[]string) probe {
	accept := answering("", true)
	return func(ctx context.Context, server mcp.Server) mcpweight.Result {
		*seen = append(*seen, server.Headers["Authorization"])
		return accept(ctx, server)
	}
}

func (d *desk) stored(t *testing.T, server string) mcp.Record {
	t.Helper()
	record, ok := d.store.FindMCPServer(server)
	if !ok {
		t.Fatalf("%s left the registry", server)
	}
	return record
}
