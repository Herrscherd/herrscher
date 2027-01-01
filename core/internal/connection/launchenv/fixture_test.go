package launchenv_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	ana            = "ana"
	workConnection = "testbackend:work"
	storedToken    = "herrscher-sentinel-testbackend-oauth"
	leasedPrefix   = "hsk_"
	loopback       = "http://127.0.0.1:"
	realKey        = "sk-real-value"

	tokenKind       = "tokkind"
	tokenKindEnv    = "TOKKIND_OAUTH_TOKEN"
	tokenKindURL    = "TOKKIND_BASE_URL"
	tokenConnection = "tokkind:work"

	awaitLimit = 10 * time.Second
)

var errNoGateway = errors.New("no gateway credentials")

type desk struct {
	store    *state.State
	tokens   connection.Tokens
	profiles accounts.Store
	needs    launchenv.Needs
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	keyring.MockInit()
	d := &desk{
		store:    state.NewState(filepath.Join(t.TempDir(), "state.json")),
		tokens:   connection.NewTokens(t.TempDir()),
		profiles: accounts.Store{Root: filepath.Join(t.TempDir(), "accounts")},
	}
	for _, person := range []string{authz.LocalPersonID, ana} {
		if err := d.store.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	d.needs = launchenv.Needs{
		Messages: clitext.NewMessages(),
		Profiles: func() (accounts.Store, error) { return d.profiles, nil },
		Tokens:   d.tokens,
		Holder:   connection.NewStanding(d.store, time.Now),
		Gateway:  func() (contracts.GatewayCreds, error) { return contracts.GatewayCreds{}, errNoGateway },
	}
	return d
}

func (d *desk) prepare(launch launchenv.Launch) *launchenv.Environment {
	return launchenv.New(d.needs, launch)
}

func (d *desk) session(t *testing.T, vendor string, launch launchenv.Launch) map[string]string {
	t.Helper()
	access, err := d.prepare(launch).Session(t.Context(), vendor, launchenv.Access{})
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	t.Cleanup(access.Release)
	return access.Env
}

func (d *desk) declare(t *testing.T, connID string) {
	t.Helper()
	if err := d.store.AddDeclaredConnection(connID, backendfixture.Kind, authz.LocalPersonID, false, noComputed); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) declareWithToken(t *testing.T, connID string) {
	t.Helper()
	d.declare(t, connID)
	d.storeToken(t, connID, storedToken)
}

func (d *desk) storeToken(t *testing.T, connID, token string) {
	t.Helper()
	if err := d.tokens.Store(t.Context(), connID, token); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) shareWithAna(t *testing.T, connID string, level contracts.Level) {
	t.Helper()
	share := connection.Share{Connection: connID, Kind: connection.ShareToPerson, Target: ana, Level: level, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	if err := d.store.PutShare(share, noComputed); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) profile(t *testing.T, raw string) (contracts.ProfileName, string) {
	t.Helper()
	name, err := contracts.ParseProfileName(raw)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := d.profiles.Create(backendfixture.Kind, name)
	if err != nil {
		t.Fatal(err)
	}
	return name, dir
}

func (d *desk) defaultProfile(t *testing.T, raw string) string {
	t.Helper()
	name, dir := d.profile(t, raw)
	if err := d.profiles.SetDefault(t.Context(), backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (d *desk) runProxy(t *testing.T, recorder keyproxy.Recorder) *keyproxy.Proxy {
	t.Helper()
	d.needs.Keys = openProxy(t, config.ProviderKeys{Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}}, recorder)
	return d.needs.Keys
}

func openProxy(t *testing.T, pool config.ProviderKeys, recorder keyproxy.Recorder) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{backendfixture.Provider: pool}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, name string) (string, error) { return realKey + name, nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, slog.New(slog.DiscardHandler), recorder)
	if err != nil {
		t.Fatalf("keyproxy.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := proxy.Close(context.Background()); closeErr != nil {
			t.Errorf("close key proxy: %v", closeErr)
		}
	})
	return proxy
}

func noComputed() (map[string]bool, error) {
	return make(map[string]bool), nil
}

func registerTokenKind(t *testing.T, upstream string) {
	t.Helper()
	emptyRegistry(t)
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: tokenKind, Category: contracts.CategoryBackend},
		Declaration: &backend.Declaration{
			Token:    backend.TokenDeclaration{Env: tokenKindEnv, VaultPrefix: "tokkind-oauth", SetupCommand: []string{tokenKind, "setup-token"}},
			Gateway:  backend.GatewayEnv{BaseURLEnv: tokenKindURL, Provider: "tokkind-pool", Auth: backend.GatewayAuthBearer},
			Upstream: backend.UpstreamDeclaration{BaseURL: upstream, Auth: backend.GatewayAuthBearer},
		},
	})
	backendfixture.DeclarePool(&plugin.Default, backendfixture.Provider, backend.UpstreamDeclaration{BaseURL: "https://api.testpool.example", Auth: backend.GatewayAuthBearer})
}

func emptyRegistry(t *testing.T) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
}

func requireNoSecret(t *testing.T, env map[string]string, secret string) {
	t.Helper()
	for name, value := range env {
		if strings.Contains(value, secret) {
			t.Fatalf("%s carries the secret in clear", name)
		}
	}
}

func askProxy(t *testing.T, base, token string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/v1/messages", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, readErr := io.Copy(io.Discard, response.Body); readErr != nil {
		t.Fatal(readErr)
	}
	if closeErr := response.Body.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	return response.StatusCode
}

type journalSpy struct {
	mu      sync.Mutex
	calls   []keyproxy.Call
	changed chan struct{}
}

func newJournalSpy() *journalSpy {
	return &journalSpy{changed: make(chan struct{}, 1)}
}

func (s *journalSpy) Record(call keyproxy.Call) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *journalSpy) all() []keyproxy.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]keyproxy.Call(nil), s.calls...)
}

func (s *journalSpy) onlyCall(t *testing.T) keyproxy.Call {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), awaitLimit)
	defer cancel()
	for len(s.all()) == 0 {
		select {
		case <-s.changed:
		case <-ctx.Done():
			t.Fatal("the journal recorded no call")
		}
	}
	calls := s.all()
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want one call", calls)
	}
	return calls[0]
}

type recordingUpstream struct {
	mu     sync.Mutex
	bearer []string
}

func (u *recordingUpstream) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	u.mu.Lock()
	u.bearer = append(u.bearer, request.Header.Get("Authorization"))
	u.mu.Unlock()
	writer.WriteHeader(http.StatusOK)
}

func (u *recordingUpstream) received() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.bearer...)
}
