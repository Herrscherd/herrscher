package mcpregistry

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const probedServers = 8

type probeProvider struct {
	server   *httptest.Server
	inflight atomic.Int32
	peak     atomic.Int32
	finished atomic.Int32
	atFour   chan struct{}
	openGate sync.Once
}

func newProbeProvider(t *testing.T, hold func(name string, p *probeProvider)) *probeProvider {
	t.Helper()
	p := &probeProvider{atFour: make(chan struct{})}
	p.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := p.inflight.Add(1)
		for {
			old := p.peak.Load()
			if now <= old || p.peak.CompareAndSwap(old, now) {
				break
			}
		}
		if now == probeConcurrency+1 {
			p.openGate.Do(func() { close(p.atFour) })
		}
		hold(strings.TrimPrefix(r.URL.Path, "/"), p)
		p.inflight.Add(-1)
		p.finished.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func probeRegistry(t *testing.T, provider *probeProvider) (*state.State, *Keeper) {
	t.Helper()
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	dir := t.TempDir()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	var records []state.MCPServer
	for i := range probedServers {
		name := fmt.Sprintf("s%d", i)
		record := oauthRecord(name)
		record.URL = provider.server.URL + "/" + name
		record.OAuth.TokenURL = provider.server.URL + "/token"
		record.EnvKeys = []string{"A", "B"}
		records = append(records, record)
		fresh := oauthflow.Tokens{AccessToken: "AT-" + name, RefreshToken: "RT", Expiry: time.Now().Add(time.Hour)}
		if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot(name), fresh); err != nil {
			t.Fatal(err)
		}
		if err := Store(t.Context(), dir, name, map[string]string{"A": name + "-a", "B": name + "-b"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddMCPServers(records); err != nil {
		t.Fatal(err)
	}
	return store, NewKeeperWithClient(dir, providerClient(provider.server))
}

func TestServersProbesAtMostProbeConcurrencyAtOnceAndNotSerially(t *testing.T) {
	provider := newProbeProvider(t, func(_ string, p *probeProvider) {
		select {
		case <-p.atFour:
		case <-time.After(2 * time.Second):
		}
	})
	store, keeper := probeRegistry(t, provider)

	servers, err := Servers(t.Context(), store, keeper, Scope{})
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	if len(servers) != probedServers {
		t.Fatalf("Servers returned %d servers, want %d", len(servers), probedServers)
	}
	if got := provider.peak.Load(); got != probeConcurrency {
		t.Fatalf("peak of concurrent probes = %d, want exactly %d (parallel and bounded)", got, probeConcurrency)
	}
}

func TestServersKeepsTheRegistryOrderWhenTheFirstProbeFinishesLast(t *testing.T) {
	provider := newProbeProvider(t, func(name string, p *probeProvider) {
		if name == "s0" {
			for p.finished.Load() < probedServers-1 {
				time.Sleep(time.Millisecond)
			}
		}
	})
	store, keeper := probeRegistry(t, provider)

	servers, err := Servers(t.Context(), store, keeper, Scope{})
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	for idx, server := range servers {
		if want := fmt.Sprintf("s%d", idx); server.Name != want {
			t.Fatalf("servers[%d] = %q, want %q: output must follow the registry order, not the probe completion order", idx, server.Name, want)
		}
	}
}

func TestServersGivesEachServerItsOwnEnvironmentAndToken(t *testing.T) {
	provider := newProbeProvider(t, func(string, *probeProvider) {})
	store, keeper := probeRegistry(t, provider)

	servers, err := Servers(t.Context(), store, keeper, Scope{})
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	for _, server := range servers {
		want := map[string]string{"A": server.Name + "-a", "B": server.Name + "-b"}
		if fmt.Sprint(server.Env) != fmt.Sprint(want) {
			t.Fatalf("server %s env = %v, want %v", server.Name, server.Env, want)
		}
		if got := server.Headers["Authorization"]; got != "Bearer AT-"+server.Name {
			t.Fatalf("server %s Authorization = %q, want its own token", server.Name, got)
		}
	}
}
