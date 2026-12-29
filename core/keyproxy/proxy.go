// Package keyproxy is the host reverse proxy that spawned CLIs reach through a per-spawn token, rotating a provider key pool behind it.
package keyproxy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// AuthStyle is the header a provider reads its key from.
type AuthStyle string

const (
	// AuthXAPIKey sends the key in the x-api-key header.
	AuthXAPIKey AuthStyle = "x-api-key"
	// AuthBearer sends the key as a bearer token.
	AuthBearer AuthStyle = "bearer"
)

const (
	tokenBytes        = 32
	tokenPrefix       = "hsk_"
	tombstoneLimit    = 256
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 5 * time.Second
	dialTimeout       = 30 * time.Second
	responseTimeout   = 10 * time.Minute
	idleConnTimeout   = 90 * time.Second
	tlsHandshakeLimit = 10 * time.Second
	maxIdleConns      = 8
)

var (
	// ErrDisabled reports that the config switches the key proxy off.
	ErrDisabled = errors.New("key proxy is disabled")
	// ErrProxyClosed reports a grant asked of a closed proxy.
	ErrProxyClosed = errors.New("key proxy is closed")
	// ErrNoListener reports a proxy that could not bind a loopback port.
	ErrNoListener = errors.New("key proxy could not bind a loopback port")
)

// Route is what a grant forwards to: upstream, key header and key pool. LevelOf names the level a
// request needs; when nil, reads need the read level and every other method needs the write level.
type Route struct {
	Upstream *url.URL
	Auth     AuthStyle
	Pool     *Pool
	LevelOf  func(*http.Request) contracts.Level
}

func (r Route) levelOf(request *http.Request) contracts.Level {
	if r.LevelOf != nil {
		return r.LevelOf(request)
	}
	return defaultLevel(request)
}

// Grant is the base URL and token a spawned CLI receives in place of its key.
type Grant struct {
	BaseURL string
	Token   string
	release func()
}

// Release revokes the grant's token; calling it again is harmless.
func (g Grant) Release() {
	if g.release != nil {
		g.release()
	}
}

type grant struct {
	route   Route
	lease   Lease
	expires time.Time
}

type tombstone struct {
	digest  [sha256.Size]byte
	route   Route
	lease   Lease
	outcome Outcome
}

// Proxy is the running reverse proxy, created by Open and closed by Close.
type Proxy struct {
	log       *slog.Logger
	providers map[string]Route
	transport *http.Transport
	listener  net.Listener
	server    *http.Server
	served    chan struct{}
	recorder  Recorder
	now       func() time.Time

	budget *bodyBudget

	mu     sync.Mutex
	grants map[string]*grant
	tombs  []tombstone
	closed bool
}

// Open loads every configured key and starts serving; it returns ErrDisabled when the proxy is off.
// The recorder, when not nil, keeps every call the proxy relays or refuses.
func Open(ctx context.Context, keys *config.KeysConfig, loader Loader, log *slog.Logger, recorder Recorder) (*Proxy, error) {
	loaded, err := Load(ctx, keys, loader)
	if err != nil {
		return nil, err
	}
	return loaded.Serve(ctx, log, recorder)
}

// Loaded holds every configured key, read and checked, before the proxy listens.
type Loaded struct {
	providers map[string]Route
}

// Load reads every configured key without binding a listener; it returns ErrDisabled when the proxy is off.
func Load(ctx context.Context, keys *config.KeysConfig, loader Loader) (Loaded, error) {
	if !keys.ProxyEnabled() {
		return Loaded{}, ErrDisabled
	}
	providers, err := loadProviders(ctx, keys, loader)
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{providers: providers}, nil
}

// Check validates every provider and reads every key source from the vault; it
// returns ErrDisabled when the proxy is off.
func Check(ctx context.Context, keys *config.KeysConfig, loader Loader) error {
	if !keys.ProxyEnabled() {
		return ErrDisabled
	}
	for name, provider := range keys.Providers {
		if err := checkProvider(ctx, name, provider, loader); err != nil {
			return fmt.Errorf("keys.providers.%s: %w", name, err)
		}
	}
	return nil
}

func checkProvider(ctx context.Context, name string, provider config.ProviderKeys, loader Loader) error {
	if _, _, err := providerDefaults(name, provider.BaseURL); err != nil {
		return err
	}
	for index := range provider.Sources {
		if _, err := loader.Load(ctx, provider.Sources[index]); err != nil {
			return err
		}
	}
	return nil
}

// Enabled tells whether the proxy has keys to serve.
func (l Loaded) Enabled() bool {
	return l.providers != nil
}

// Serve binds the loopback listener and starts forwarding with the loaded keys;
// it returns ErrDisabled for the zero Loaded that a disabled Load leaves.
func (l Loaded) Serve(ctx context.Context, log *slog.Logger, recorder Recorder) (*Proxy, error) {
	providers := l.providers
	if providers == nil {
		return nil, ErrDisabled
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, errors.Join(ErrNoListener, err)
	}
	proxy := &Proxy{
		log:       log,
		providers: providers,
		transport: newTransport(),
		listener:  listener,
		served:    make(chan struct{}),
		recorder:  recorder,
		now:       time.Now,
		budget:    &bodyBudget{limit: maxBufferedBytes},
		grants:    make(map[string]*grant),
	}
	proxy.server = &http.Server{Handler: proxy, ReadHeaderTimeout: readHeaderTimeout}
	go proxy.serve()
	return proxy, nil
}

func newTransport() *http.Transport {
	return &http.Transport{
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSHandshakeTimeout:   tlsHandshakeLimit,
		ResponseHeaderTimeout: responseTimeout,
		IdleConnTimeout:       idleConnTimeout,
		MaxIdleConns:          maxIdleConns,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       tlspolicy.ThirdParty(),
	}
}

func (p *Proxy) serve() {
	defer close(p.served)
	if err := p.server.Serve(p.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		p.log.Error("key proxy stopped", "err", err)
	}
}

func loadProviders(ctx context.Context, keys *config.KeysConfig, loader Loader) (map[string]Route, error) {
	providers := make(map[string]Route, len(keys.Providers))
	for name, provider := range keys.Providers {
		route, err := loadProvider(ctx, name, provider, loader)
		if err != nil {
			return nil, fmt.Errorf("keys.providers.%s: %w", name, err)
		}
		providers[name] = route
	}
	return providers, nil
}

func loadProvider(ctx context.Context, name string, provider config.ProviderKeys, loader Loader) (Route, error) {
	upstream, auth, err := providerDefaults(name, provider.BaseURL)
	if err != nil {
		return Route{}, err
	}
	secrets := make([]Secret, 0, len(provider.Sources))
	for index := range provider.Sources {
		secret, err := loader.Load(ctx, provider.Sources[index])
		if err != nil {
			return Route{}, err
		}
		secrets = append(secrets, secret)
	}
	return Route{Upstream: upstream, Auth: auth, Pool: PoolFromConfig(name, secrets, provider)}, nil
}

func providerDefaults(name, baseURL string) (*url.URL, AuthStyle, error) {
	declared, known := declaration.Upstream(name)
	if !known {
		return nil, "", fmt.Errorf("%q: %w", name, config.ErrKeysProvider)
	}
	upstream, err := parseBase(baseURL, declared.BaseURL)
	return upstream, AuthStyleOf(declared.Auth), err
}

// AuthStyleOf returns the header a declared authentication sends the key in.
func AuthStyleOf(auth backend.GatewayAuth) AuthStyle {
	if auth == backend.GatewayAuthBearer {
		return AuthBearer
	}
	return AuthXAPIKey
}

func parseBase(configured, fallback string) (*url.URL, error) {
	if configured == "" {
		configured = fallback
	}
	parsed, err := url.Parse(configured)
	if err != nil {
		return nil, fmt.Errorf("base URL %q: %w", configured, err)
	}
	return parsed, nil
}

// Provider returns the route of a configured provider.
func (p *Proxy) Provider(name string) (Route, bool) {
	route, ok := p.providers[name]
	return route, ok
}

// Listen returns the loopback address the proxy serves on.
func (p *Proxy) Listen() string {
	return p.listener.Addr().String()
}

// Pools returns the state of every provider pool at now, sorted by provider.
func (p *Proxy) Pools(now time.Time) []PoolState {
	states := make([]PoolState, 0, len(p.providers))
	for _, name := range slices.Sorted(maps.Keys(p.providers)) {
		states = append(states, p.providers[name].Pool.State(now))
	}
	return states
}

// SecretRoute builds a route to an upstream that one secret authenticates, such as the gateway or a connection token.
func SecretRoute(upstream *url.URL, auth AuthStyle, secret Secret) Route {
	return Route{Upstream: upstream, Auth: auth, Pool: SingleKeyPool(secret.Name(), secret)}
}

// Grant mints a token for one spawn, valid for the lease: it expires once its time to live passes
// without a call, and every admitted call or RenewSession pushes that deadline back.
func (p *Proxy) Grant(route Route, lease Lease) (Grant, error) {
	if err := lease.validate(); err != nil {
		return Grant{}, err
	}
	token, err := newToken()
	if err != nil {
		return Grant{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return Grant{}, ErrProxyClosed
	}
	p.grants[token] = &grant{route: route, lease: lease, expires: p.now().Add(lease.TTL)}
	return Grant{
		BaseURL: "http://" + p.listener.Addr().String(),
		Token:   token,
		release: func() { p.Revoke(token) },
	}, nil
}

func newToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("mint key proxy token: %w", err)
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// Revoke ends the grant that owns token; the next call presenting it is refused as revoked.
func (p *Proxy) Revoke(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, found := p.grants[token]
	if !found {
		return
	}
	delete(p.grants, token)
	p.bury(token, entry, OutcomeRevoked)
}

// RevokeLease ends every grant of connection, or only those of session when session is not empty,
// and returns how many it ended.
func (p *Proxy) RevokeLease(connection, session string) int {
	if connection == "" {
		return 0
	}
	return p.revokeWhere(func(lease Lease) bool {
		return lease.Connection == connection && (session == "" || lease.Session == session)
	})
}

// RevokePerson ends every grant of connection leased to person and returns how many it ended.
func (p *Proxy) RevokePerson(connection, person string) int {
	if connection == "" || person == "" {
		return 0
	}
	return p.revokeWhere(func(lease Lease) bool {
		return lease.Connection == connection && lease.Person == person
	})
}

// RevokeConnection ends every grant of connection and returns how many it ended.
func (p *Proxy) RevokeConnection(connection string) int {
	return p.RevokeLease(connection, "")
}

// RevokeSession ends every grant of session and returns how many it ended.
func (p *Proxy) RevokeSession(session string) int {
	if session == "" {
		return 0
	}
	return p.revokeWhere(func(lease Lease) bool { return lease.Session == session })
}

// RenewSession pushes the deadline of every grant of session to now plus its time to live, lapsed or
// not, and returns how many grants it renewed.
func (p *Proxy) RenewSession(session string) int {
	if session == "" {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	renewed := 0
	for _, entry := range p.grants {
		if entry.lease.Session == session {
			entry.expires = now.Add(entry.lease.TTL)
			renewed++
		}
	}
	return renewed
}

func (p *Proxy) revokeWhere(match func(Lease) bool) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	ended := 0
	for token, entry := range p.grants {
		if !match(entry.lease) {
			continue
		}
		delete(p.grants, token)
		p.bury(token, entry, OutcomeRevoked)
		ended++
	}
	return ended
}

func (p *Proxy) bury(token string, entry *grant, outcome Outcome) {
	p.tombs = append(p.tombs, tombstone{
		digest:  sha256.Sum256([]byte(token)),
		route:   entry.route,
		lease:   entry.lease,
		outcome: outcome,
	})
	if excess := len(p.tombs) - tombstoneLimit; excess > 0 {
		p.tombs = slices.Delete(p.tombs, 0, excess)
	}
}

// Close revokes every grant and stops the listener.
func (p *Proxy) Close(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	clear(p.grants)
	p.mu.Unlock()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	err := p.server.Shutdown(shutdownCtx)
	<-p.served
	return err
}

type standing int

const (
	standingUnknown standing = iota
	standingAdmitted
	standingLevelRefused
	standingDead
)

type verdict struct {
	standing standing
	route    Route
	lease    Lease
	required contracts.Level
	outcome  Outcome
}

func (p *Proxy) currentTime() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now()
}

func (p *Proxy) admit(presented string, request *http.Request, now time.Time) verdict {
	p.mu.Lock()
	defer p.mu.Unlock()
	if entry, found := p.grantFor(presented); found {
		required := entry.route.levelOf(request)
		if !now.Before(entry.expires) {
			return verdict{standing: standingDead, route: entry.route, lease: entry.lease, required: required, outcome: OutcomeExpired}
		}
		if !levelReaches(entry.lease.Level, required) {
			return verdict{standing: standingLevelRefused, route: entry.route, lease: entry.lease, required: required}
		}
		entry.expires = now.Add(entry.lease.TTL)
		return verdict{standing: standingAdmitted, route: entry.route, lease: entry.lease, required: required}
	}
	if stone, found := p.tombstoneFor(presented); found {
		return verdict{standing: standingDead, route: stone.route, lease: stone.lease, required: stone.route.levelOf(request), outcome: stone.outcome}
	}
	return verdict{standing: standingUnknown}
}

func (p *Proxy) grantFor(presented string) (*grant, bool) {
	var found *grant
	for token, entry := range p.grants {
		if subtle.ConstantTimeCompare([]byte(presented), []byte(token)) == 1 {
			found = entry
		}
	}
	return found, found != nil
}

func (p *Proxy) tombstoneFor(presented string) (tombstone, bool) {
	digest := sha256.Sum256([]byte(presented))
	for index := range p.tombs {
		if subtle.ConstantTimeCompare(digest[:], p.tombs[index].digest[:]) == 1 {
			return p.tombs[index], true
		}
	}
	return tombstone{}, false
}

func presentedToken(header http.Header) string {
	if key := header.Get("X-Api-Key"); key != "" {
		return key
	}
	scheme, token, found := strings.Cut(header.Get("Authorization"), " ")
	if found && strings.EqualFold(scheme, "Bearer") {
		return token
	}
	return ""
}

// ServeHTTP authenticates the spawn that made the request, checks its level, forwards it, and
// records the call under the connection it belongs to.
func (p *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	now := p.currentTime()
	result := p.admit(presentedToken(request.Header), request, now)
	call := Call{
		Time:       now,
		Connection: result.lease.Connection,
		Person:     result.lease.Person,
		Session:    result.lease.Session,
		Method:     request.Method,
		Path:       request.URL.Path,
		Level:      result.required,
	}
	call.bound()
	switch result.standing {
	case standingUnknown:
		p.log.Warn("key proxy refused a request without a valid token", "path", call.Path)
		http.Error(writer, unknownGrantMessage, http.StatusUnauthorized)
	case standingDead:
		call.Outcome, call.Status = result.outcome, http.StatusUnauthorized
		p.record(call)
		http.Error(writer, deadTokenMessage(result.lease.Connection, result.outcome), http.StatusUnauthorized)
	case standingLevelRefused:
		call.Outcome, call.Status = OutcomeRefusedLevel, http.StatusForbidden
		p.record(call)
		http.Error(writer, levelMessage(result.lease, result.required), http.StatusForbidden)
	case standingAdmitted:
		relayed := &statusWriter{ResponseWriter: writer}
		p.forward(relayed, request, result.route)
		call.Status = relayed.code()
		call.Outcome = outcomeOf(call.Status)
		p.record(call)
	}
}

const unknownGrantMessage = "unknown or revoked proxy token"

func deadTokenMessage(connection string, outcome Outcome) string {
	return fmt.Sprintf("the proxy token of connection %s is %s", connection, outcome)
}

func levelMessage(lease Lease, required contracts.Level) string {
	return fmt.Sprintf("connection %s: the token holds level %s, the call needs level %s", lease.Connection, lease.Level, required)
}

func outcomeOf(status int) Outcome {
	if status >= http.StatusInternalServerError {
		return OutcomeFailed
	}
	return OutcomeDone
}

type statusWriter struct {
	http.ResponseWriter

	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusWriter) code() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}
