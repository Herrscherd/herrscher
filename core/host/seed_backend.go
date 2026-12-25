package host

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/lease"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/usage"
)

// BackendRequest is everything building a backend needs.
type BackendRequest struct {
	Vendor       string
	Cmd          string
	Kind         string
	Dir          string
	Resume       string
	ModelID      string
	Account      string
	Connection   string
	AccountRoot  string
	Limits       *usage.LimitsCache
	Plugins      []contracts.Plugin
	Keys         *keyproxy.Proxy
	Models       *modelcatalog.Discovery
	Session      string
	Person       string
	SessionToken string
	SkillRoot    string
	LibraryRoot  string

	mcpConfig sessionMCPConfig
	resolver  remoteBackendResolver
	holder    connectionHolder
	held      *holdMemo
}

func (req BackendRequest) remoteResolver(messages *clitext.Messages) (remoteBackendResolver, error) {
	if req.resolver != nil {
		return req.resolver, nil
	}
	return newResolverWithTLS(messages, nil, os.Getenv("HERRSCHER_NATS"), RemoteTLSFromEnv())
}

type remoteBackendResolver interface {
	Backend(context.Context, []contracts.Plugin, ...string) (contracts.Backend, bool, error)
}

// BuildBackendFor selects and constructs a backend. A remote resolver backend
// wins when configured; otherwise the matching registered plugin is built
// with the invocation, kind, working directory, and, if a ModelID is
// supplied, the environment variables its route requires.
func BuildBackendFor(ctx context.Context, owner *clitext.Messages, req BackendRequest) (contracts.Backend, error) {
	return buildBackendFor(ctx, owner, req)
}

func (req BackendRequest) backendPlugins() []contracts.Plugin {
	if req.Plugins != nil {
		return req.Plugins
	}
	return contracts.Default.Backends()
}

func buildBackendFor(ctx context.Context, messages *clitext.Messages, req BackendRequest) (contracts.Backend, error) {
	backend, release, err := buildBackend(ctx, messages, req)
	if err != nil {
		return nil, err
	}
	return lease.Wrap(backend, release), nil
}

func buildBackend(ctx context.Context, messages *clitext.Messages, req BackendRequest) (contracts.Backend, func(), error) {
	req = req.withHoldMemo()
	plugins := req.backendPlugins()
	if req.ModelID == "" && modelcatalog.ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly {
		return nil, noRelease, errGatewayOnlyNoModel
	}
	req.Models.EnsureListedFor(ctx, plugins, req.ModelID)
	desired, entry, err := chooseVendor(req.Vendor, req.Cmd, req.ModelID, plugins, req.Models)
	if err != nil {
		return nil, noRelease, err
	}
	route, err := routeFor(messages, req.ModelID, entry, req.Keys, relayOwner{Session: req.Session, Person: req.Person})
	if err != nil {
		return nil, noRelease, err
	}
	failWith := func(err error) (contracts.Backend, func(), error) {
		route.lease()()
		return nil, noRelease, errors.Join(err, req.refundHold())
	}
	remote, err := req.remoteResolver(messages)
	if err != nil {
		return failWith(err)
	}
	backend, fromRemote, err := remote.Backend(ctx, plugins, desired)
	if err != nil {
		return failWith(err)
	}
	if fromRemote {
		if refusal := req.remoteRefusal(messages, route); refusal != nil {
			return failWith(refusal)
		}
		return remoteBackend{Backend: backend}, noRelease, nil
	}
	plugin, err := selectBackend(desired, plugins)
	if err != nil {
		return failWith(err)
	}
	cfg, err := contracts.Resolve(plugin.Manifest.Config, os.Getenv)
	if err != nil {
		return failWith(err)
	}
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	if refusal := req.connectionTokenRefusal(ctx, messages, plugin); refusal != nil {
		return failWith(refusal)
	}
	env, release, err := sessionEnv(ctx, messages, req, desired, route)
	if err != nil {
		return failWith(err)
	}
	route.env = env
	req.Cmd = commandFor(plugin.Manifest.Kind, req.Cmd, plugins)
	applyBackendRequest(cfg.Settings, req, route)
	backend, err = plugin.Backend(ctx, cfg)
	if err != nil {
		release()
		return nil, noRelease, errors.Join(err, req.refundHold())
	}
	return backend, release, nil
}

type modelRoute struct {
	env   map[string]string
	arg   string
	grant func()
}

func (r modelRoute) lease() func() {
	if r.grant == nil {
		return noRelease
	}
	return r.grant
}

func chooseVendor(requested, cmd, modelID string, plugins []contracts.Plugin, models *modelcatalog.Discovery) (string, modelcatalog.Entry, error) {
	if modelID == "" {
		return firstNonEmpty(requested, vendorOfCmd(cmd, plugins), os.Getenv("HERRSCHER_BACKEND")), modelcatalog.Entry{}, nil
	}
	vendor := requested
	if vendor == "" {
		vendor = os.Getenv("HERRSCHER_BACKEND")
	}
	entry, err := modelcatalog.Lookup(plugins, modelcatalog.ResolvePolicy(envx.Getenv), models.Sources(), modelID)
	if err != nil {
		return "", modelcatalog.Entry{}, err
	}
	if vendor == "" {
		return entry.Vendor, entry, nil
	}
	if vendor != entry.Vendor {
		return "", modelcatalog.Entry{}, &modelcatalog.BackendMismatchError{Model: modelID, Owner: entry.Vendor, Requested: vendor}
	}
	return vendor, entry, nil
}

func routeFor(messages *clitext.Messages, modelID string, entry modelcatalog.Entry, keys *keyproxy.Proxy, owner relayOwner) (modelRoute, error) {
	if modelID == "" {
		return modelRoute{}, nil
	}
	env, release, err := spawnEnvVia(messages, entry, os.Getenv, keys, owner)
	if err != nil {
		return modelRoute{}, err
	}
	return modelRoute{env: env, arg: entry.Arg, grant: release}, nil
}

func (req BackendRequest) remoteRefusal(messages *clitext.Messages, route modelRoute) error {
	if len(route.env) > 0 {
		return &gatewayEnvUnsupportedError{messages: messages, Model: req.ModelID}
	}
	return req.remoteAccountRefusal(messages)
}

// RemoteAccountRefusal refuses an account on a remote backend, which resolves accounts in its own store.
func (req BackendRequest) RemoteAccountRefusal(owner *clitext.Messages) error {
	return req.remoteAccountRefusal(owner)
}

func (req BackendRequest) remoteAccountRefusal(messages *clitext.Messages) error {
	if req.Account != "" {
		return &remoteAccountError{messages: messages, Account: req.Account}
	}
	return nil
}

func commandFor(vendor, cmd string, plugins []contracts.Plugin) string {
	if owner := vendorOfCmd(cmd, plugins); owner != "" && owner != vendor {
		return ""
	}
	return cmd
}

func applyBackendRequest(settings map[string]string, req BackendRequest, route modelRoute) {
	setIfPresent(settings, "cmd", req.Cmd)
	setIfPresent(settings, "kind", req.Kind)
	setIfPresent(settings, "dir", req.Dir)
	setIfPresent(settings, "resume", req.Resume)
	setIfPresent(settings, "skill-root", req.SkillRoot)
	setIfPresent(settings, "library-root", req.LibraryRoot)
	setIfPresent(settings, "model", route.arg)
	if env := req.mcpConfig.into(withSessionIdentity(route.env, req.Session, req.SessionToken)); len(env) > 0 {
		settings["env"] = contracts.EncodeEnvSetting(env)
	}
}

func withSessionIdentity(env map[string]string, session, token string) map[string]string {
	if session == "" {
		return env
	}
	identity := make(map[string]string, len(env)+1)
	maps.Copy(identity, env)
	identity[control.SessionVar] = session
	if token != "" {
		identity[control.ApprovalKeyVar] = token
	}
	return identity
}

func setIfPresent(settings map[string]string, key, value string) {
	if value != "" {
		settings[key] = value
	}
}

func newSeedBackendWithToken(ctx context.Context, messages *clitext.Messages, sess state.Session, keys *keyproxy.Proxy, models *modelcatalog.Discovery, limits *usage.LimitsCache, token string, mcpConfig sessionMCPConfig, holder connectionHolder) (contracts.Backend, error) {
	dir := seedBackendDir(sess)
	return buildBackendFor(ctx, messages, BackendRequest{
		Vendor:       sess.Vendor,
		Cmd:          sess.Cmd,
		Kind:         sess.Backend,
		Dir:          dir,
		SkillRoot:    learnedHomeOf(seedRunDir(sess)),
		LibraryRoot:  EnsureSkillProjectionRoot(Logger(false).With("component", "backend"), DefaultStatePath(), sess.Name),
		Resume:       sess.ResumeToken,
		ModelID:      sess.ModelID,
		Account:      sess.Account,
		Connection:   sess.Connection,
		Limits:       limits,
		Keys:         keys,
		Models:       models,
		Session:      sess.Name,
		Person:       sess.Person,
		SessionToken: token,
		mcpConfig:    mcpConfig,
		holder:       holder,
	})
}

func seedBackendDir(sess state.Session) string {
	dir := sess.Dir
	if dir == "" {
		dir = sess.Worktree
	}
	return resolveBackendDir(dir)
}

func seedRunDir(sess state.Session) string {
	if dir := seedBackendDir(sess); dir != "" {
		return dir
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func learnedHomeOf(dir string) string {
	if dir == "" || skills.LinkedLearnedDir(dir) != "" {
		return ""
	}
	return skills.LearnedHome(dir)
}

func resolveBackendDir(dir string) string {
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	if filepath.IsAbs(dir) {
		return dir
	}
	cwd, err := os.Getwd()
	if err != nil {
		return dir
	}
	cwd = filepath.Clean(cwd)
	suffix := string(os.PathSeparator) + dir
	if (os.PathSeparator == '\\' && strings.HasSuffix(strings.ToLower(cwd), strings.ToLower(suffix))) ||
		(os.PathSeparator != '\\' && strings.HasSuffix(cwd, suffix)) {
		return cwd
	}
	return filepath.Join(cwd, dir)
}

// PreferredBackend names the backend the operator chose through HERRSCHER_BACKEND.
func PreferredBackend(getenv func(string) string) string {
	return getenv("HERRSCHER_BACKEND")
}

func selectBackend(desired string, plugins []contracts.Plugin) (contracts.Plugin, error) {
	if desired != "" {
		return selectNamedBackend(desired, plugins)
	}
	return soleBackend(plugins)
}

func selectNamedBackend(desired string, plugins []contracts.Plugin) (contracts.Plugin, error) {
	for idx := range plugins {
		plugin := plugins[idx]
		if plugin.Backend != nil && plugin.Manifest.Kind == desired {
			return plugin, nil
		}
	}
	return contracts.Plugin{}, &UnknownError{Kind: "backend", Name: desired}
}

func soleBackend(plugins []contracts.Plugin) (contracts.Plugin, error) {
	var backends []contracts.Plugin
	for idx := range plugins {
		if plugins[idx].Backend != nil {
			backends = append(backends, plugins[idx])
		}
	}
	switch len(backends) {
	case 0:
		return contracts.Plugin{}, errNoBackendPlugin
	case 1:
		return backends[0], nil
	}
	return contracts.Plugin{}, errDefaultBackendUnset
}
