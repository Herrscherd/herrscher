package host

import (
	"context"
	"errors"
	"maps"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/agent/provision"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/lease"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/statedir"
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

	mcpConfig provision.SessionConfig
	holder    launchenv.Holder
}

// BuildBackendFor selects and constructs a backend: the matching registered
// plugin, built with the invocation, kind, working directory, and, if a
// ModelID is supplied, the environment variables its route requires.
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
	chooser := backends.Chooser{Installed: req.backendPlugins(), Models: req.Models}
	choice, err := chooser.ForLaunch(ctx, backends.Wish{Vendor: req.Vendor, Cmd: req.Cmd, Model: req.ModelID})
	if err != nil {
		return nil, err
	}
	credentials := req.credentials(messages)
	backend, err := startBackend(ctx, req, choice, credentials)
	if err != nil {
		return nil, errors.Join(err, credentials.Refund())
	}
	return backend, nil
}

func startBackend(ctx context.Context, req BackendRequest, choice backends.Choice, credentials *launchenv.Environment) (contracts.Backend, error) {
	cfg, err := contracts.Resolve(choice.Plugin.Manifest.Config, os.Getenv)
	if err != nil {
		return nil, err
	}
	routed, err := credentials.Route(routedModel(choice.Model))
	if err != nil {
		return nil, err
	}
	access, err := sessionAccess(ctx, req, choice.Plugin, credentials, routed)
	if err != nil {
		routed.Release()
		return nil, err
	}
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	req.Cmd = choice.Cmd
	applyBackendRequest(cfg.Settings, req, choice.Model.Arg, access.Env)
	backend, err := choice.Plugin.Backend(ctx, cfg)
	if err != nil {
		access.Release()
		return nil, err
	}
	return lease.Wrap(backend, access.Release), nil
}

func sessionAccess(ctx context.Context, req BackendRequest, plugin contracts.Plugin, credentials *launchenv.Environment, routed launchenv.Access) (launchenv.Access, error) {
	if err := credentials.RefuseToken(ctx, plugin.Manifest.Kind, req.quotaOf(plugin)); err != nil {
		return launchenv.Access{}, err
	}
	return credentials.Session(ctx, plugin.Manifest.Kind, routed)
}

func routedModel(model modelcatalog.Entry) launchenv.Model {
	return launchenv.Model{ID: model.ID, Vendor: model.Vendor, Arg: model.Arg, Gateway: model.Route == contracts.RouteGateway}
}

func installedBackends(models *modelcatalog.Discovery) backends.Chooser {
	return backends.Chooser{Installed: contracts.Default.Backends(), Models: models}
}

func wishOf(session *state.Session) backends.Wish {
	return backends.Wish{Vendor: session.Vendor, Cmd: session.Cmd, Model: session.ModelID}
}

func applyBackendRequest(settings map[string]string, req BackendRequest, model string, access map[string]string) {
	setIfPresent(settings, "cmd", req.Cmd)
	setIfPresent(settings, "kind", req.Kind)
	setIfPresent(settings, "dir", req.Dir)
	setIfPresent(settings, "resume", req.Resume)
	setIfPresent(settings, "skill-root", req.SkillRoot)
	setIfPresent(settings, "library-root", req.LibraryRoot)
	setIfPresent(settings, "model", model)
	if env := req.mcpConfig.Into(withSessionIdentity(access, req.Session, req.SessionToken)); len(env) > 0 {
		settings["env"] = contracts.EncodeEnvSetting(env)
	}
}

func withSessionIdentity(env map[string]string, session, token string) map[string]string {
	if session == "" {
		return env
	}
	identity := make(map[string]string, len(env)+1)
	maps.Copy(identity, env)
	identity[envx.SessionVar] = session
	if token != "" {
		identity[envx.SessionTokenVar] = token
	}
	return identity
}

func setIfPresent(settings map[string]string, key, value string) {
	if value != "" {
		settings[key] = value
	}
}

func newSeedBackendWithToken(ctx context.Context, messages *clitext.Messages, sess state.Session, keys *keyproxy.Proxy, models *modelcatalog.Discovery, limits *usage.LimitsCache, token string, mcpConfig provision.SessionConfig, holder launchenv.Holder) (contracts.Backend, error) {
	dir := seedBackendDir(sess)
	return buildBackendFor(ctx, messages, BackendRequest{
		Vendor:       sess.Vendor,
		Cmd:          sess.Cmd,
		Kind:         sess.Backend,
		Dir:          dir,
		SkillRoot:    learnedHomeOf(seedRunDir(sess)),
		LibraryRoot:  EnsureSkillProjectionRoot(Logger(false).With("component", "backend"), statedir.DefaultStatePath(), sess.Name),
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
	return launchcmd.Folder(sess.Dir, sess.Worktree)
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
