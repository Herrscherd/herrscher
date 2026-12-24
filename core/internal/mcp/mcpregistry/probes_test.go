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

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const probedServers = 8

type probeProvider struct {
	server    *httptest.Server
	inflight  atomic.Int32
	peak      atomic.Int32
	entered   chan string
	completed chan string
}

func newProbeProvider(t *testing.T, hold func(p *probeProvider, name string)) *probeProvider {
	t.Helper()
	p := &probeProvider{entered: make(chan string, probedServers), completed: make(chan string, probedServers)}
	p.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		now := p.inflight.Add(1)
		for {
			old := p.peak.Load()
			if now <= old || p.peak.CompareAndSwap(old, now) {
				break
			}
		}
		p.entered <- name
		hold(p, name)
		p.inflight.Add(-1)
		p.completed <- name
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
	var records []mcp.Record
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
		if err := storeEnvironment(t.Context(), dir, name, map[string]string{"A": name + "-a", "B": name + "-b"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddMCPServers(records); err != nil {
		t.Fatal(err)
	}
	return store, NewKeeperWithClient(dir, providerClient(provider.server))
}

func serversWithin(t *testing.T, store *state.State, keeper *Keeper) []mcp.Server {
	t.Helper()
	type result struct {
		servers []mcp.Server
		err     error
	}
	done := make(chan result, 1)
	go func() {
		servers, err := NewCatalog(store, keeper).Servers(t.Context(), Scope{})
		done <- result{servers, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("Servers: %v", got.err)
		}
		return got.servers
	case <-time.After(10 * time.Second):
		t.Fatal("Servers did not return within 10 s")
		return nil
	}
}

func TestServersProbesFourServersAtOnceAndNoFifth(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	provider := newProbeProvider(t, func(*probeProvider, string) { <-release })
	store, keeper := probeRegistry(t, provider)
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(closeRelease)

	type result struct {
		servers []mcp.Server
		err     error
	}
	done := make(chan result, 1)
	go func() {
		servers, err := NewCatalog(store, keeper).Servers(t.Context(), Scope{})
		done <- result{servers, err}
	}()
	for range 4 {
		select {
		case <-provider.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("fewer than four probes started within 2 s; the probes are not running in parallel")
		}
	}
	select {
	case <-provider.entered:
		t.Fatal("a fifth probe started while four were in flight")
	case <-time.After(200 * time.Millisecond):
	}
	closeRelease()
	var got result
	select {
	case got = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Servers did not return after the probes were released")
	}
	if got.err != nil {
		t.Fatalf("Servers: %v", got.err)
	}
	servers := got.servers
	if len(servers) != probedServers {
		t.Fatalf("Servers returned %d servers, want %d", len(servers), probedServers)
	}
	if got := provider.peak.Load(); got != 4 {
		t.Fatalf("peak of concurrent probes = %d, want exactly 4", got)
	}
}

func TestServersKeepsTheRegistryOrderWhenTheFirstProbeFinishesLast(t *testing.T) {
	provider := newProbeProvider(t, func(p *probeProvider, name string) {
		if name != "s0" {
			return
		}
		for range probedServers - 1 {
			<-p.completed
		}
	})
	store, keeper := probeRegistry(t, provider)

	servers := serversWithin(t, store, keeper)
	for idx, server := range servers {
		if want := fmt.Sprintf("s%d", idx); server.Name != want {
			t.Fatalf("servers[%d] = %q, want %q: output must follow the registry order, not the probe completion order", idx, server.Name, want)
		}
	}
}

func TestServersGivesEachServerItsOwnEnvironmentAndToken(t *testing.T) {
	provider := newProbeProvider(t, func(*probeProvider, string) {})
	store, keeper := probeRegistry(t, provider)

	servers := serversWithin(t, store, keeper)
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
