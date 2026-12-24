package mcpregistry

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	benchServers      = 8
	benchProbeLatency = 20 * time.Millisecond
)

func BenchmarkServersOAuthProbes(b *testing.B) {
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(benchProbeLatency)
		w.WriteHeader(http.StatusOK)
	}))
	b.Cleanup(provider.Close)
	keyring.MockInitWithError(errors.New("no secret service in this benchmark"))
	dir := b.TempDir()
	store := state.NewState(filepath.Join(b.TempDir(), "state.json"))
	var records []mcp.Record
	for i := range benchServers {
		name := fmt.Sprintf("s%d", i)
		record := oauthRecord(name)
		record.URL = provider.URL + "/" + name
		record.OAuth.TokenURL = provider.URL + "/token"
		record.EnvKeys = []string{"A", "B"}
		records = append(records, record)
		fresh := oauthflow.Tokens{AccessToken: "AT-" + name, RefreshToken: "RT", Expiry: time.Now().Add(time.Hour)}
		if err := (oauthflow.VaultStore{Dir: dir}).Save(b.Context(), OAuthSlot(name), fresh); err != nil {
			b.Fatal(err)
		}
		if err := storeEnvironment(b.Context(), dir, name, map[string]string{"A": name + "-a", "B": name + "-b"}); err != nil {
			b.Fatal(err)
		}
	}
	if err := store.AddMCPServers(records); err != nil {
		b.Fatal(err)
	}
	keeper := NewKeeperWithClient(dir, providerClient(provider))
	b.ResetTimer()
	for range b.N {
		servers, err := NewCatalog(store, keeper).Servers(b.Context(), Scope{})
		if err != nil {
			b.Fatal(err)
		}
		if len(servers) != benchServers {
			b.Fatalf("Servers returned %d servers, want %d", len(servers), benchServers)
		}
	}
}

func BenchmarkVaultOpenCost(b *testing.B) {
	keyring.MockInitWithError(errors.New("no secret service in this benchmark"))
	dir := b.TempDir()
	tokens := oauthflow.VaultStore{Dir: dir}
	if err := storeEnvironment(b.Context(), dir, "s0", map[string]string{"A": "a", "B": "b"}); err != nil {
		b.Fatal(err)
	}
	for i := range benchServers {
		name := fmt.Sprintf("s%d", i)
		fresh := oauthflow.Tokens{AccessToken: "AT-" + name, RefreshToken: "RT", Expiry: time.Now().Add(time.Hour)}
		if err := tokens.Save(b.Context(), OAuthSlot(name), fresh); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for range b.N {
		for i := range benchServers {
			if _, err := tokens.Load(b.Context(), OAuthSlot(fmt.Sprintf("s%d", i))); err != nil {
				b.Fatal(err)
			}
		}
	}
}
