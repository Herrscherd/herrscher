// Package agentlaunch chooses the backend of a session or of a one-shot turn and starts it with its accounts, switches and connections.
package agentlaunch

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/lease"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

// Request is everything building a backend needs.
type Request struct {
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
	Plugins      []plugin.Plugin
	Keys         *keyproxy.Proxy
	Models       *modelcatalog.Discovery
	Session      string
	Person       string
	SessionToken string
	SkillRoot    string
	LibraryRoot  string
	MCP          provision.SessionConfig
	Holder       launchenv.Holder
}

func (req Request) backendPlugins() []plugin.Plugin {
	if req.Plugins != nil {
		return req.Plugins
	}
	return plugin.Default.Backends()
}

// Build selects and constructs a backend: the matching registered
// plugin, built with the invocation, kind, working directory, and, if a
// ModelID is supplied, the environment variables its route requires.
func Build(ctx context.Context, messages *clitext.Messages, req Request) (backend.Backend, error) {
	chooser := backends.Chooser{Installed: req.backendPlugins(), Models: req.Models}
	choice, err := chooser.ForLaunch(ctx, backends.Wish{Vendor: req.Vendor, Cmd: req.Cmd, Model: req.ModelID})
	if err != nil {
		return nil, err
	}
	credentials := req.credentials(messages)
	engine, err := startBackend(ctx, req, choice, credentials)
	if err != nil {
		return nil, errors.Join(err, credentials.Refund())
	}
	return engine, nil
}

func startBackend(ctx context.Context, req Request, choice backends.Choice, credentials *launchenv.Environment) (backend.Backend, error) {
	cfg, err := plugin.Resolve(choice.Plugin.Manifest.Config, os.Getenv)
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
	engine, err := choice.Plugin.Backend(ctx, cfg)
	if err != nil {
		access.Release()
		return nil, err
	}
	return lease.Wrap(engine, access.Release), nil
}

func sessionAccess(ctx context.Context, req Request, declared plugin.Plugin, credentials *launchenv.Environment, routed launchenv.Access) (launchenv.Access, error) {
	if err := credentials.RefuseToken(ctx, declared.Manifest.Kind, req.quotaOf(declared)); err != nil {
		return launchenv.Access{}, err
	}
	return credentials.Session(ctx, declared.Manifest.Kind, routed)
}

func routedModel(model modelcatalog.Entry) launchenv.Model {
	return launchenv.Model{ID: model.ID, Vendor: model.Vendor, Arg: model.Arg, Gateway: model.Route == contracts.RouteGateway}
}

func applyBackendRequest(settings map[string]string, req Request, model string, access map[string]string) {
	setIfPresent(settings, "cmd", req.Cmd)
	setIfPresent(settings, "kind", req.Kind)
	setIfPresent(settings, "dir", req.Dir)
	setIfPresent(settings, "resume", req.Resume)
	setIfPresent(settings, "skill-root", req.SkillRoot)
	setIfPresent(settings, "library-root", req.LibraryRoot)
	setIfPresent(settings, "model", model)
	if env := req.MCP.Into(withSessionIdentity(access, req.Session, req.SessionToken)); len(env) > 0 {
		settings["env"] = backend.EncodeEnvSetting(env)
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

// Means is what the daemon lends the backend of a session.
type Means struct {
	Keys   *keyproxy.Proxy
	Models *modelcatalog.Discovery
	Limits *usage.LimitsCache
	Token  string
	MCP    provision.SessionConfig
	Holder launchenv.Holder
}

// ForSession constructs the backend of a stored session, in the directory it runs in.
func ForSession(ctx context.Context, messages *clitext.Messages, sess state.Session, means Means) (backend.Backend, error) {
	return Build(ctx, messages, Request{
		Vendor:       sess.Vendor,
		Cmd:          sess.Cmd,
		Kind:         sess.Backend,
		Dir:          launchcmd.Folder(sess.Dir, sess.Worktree),
		SkillRoot:    learnedHomeOf(launchcmd.RunFolder(sess.Dir, sess.Worktree)),
		LibraryRoot:  LibraryRoot(obs.Stderr(false).With("component", "backend"), statedir.DefaultStatePath(), sess.Name),
		Resume:       sess.ResumeToken,
		ModelID:      sess.ModelID,
		Account:      sess.Account,
		Connection:   sess.Connection,
		Limits:       means.Limits,
		Keys:         means.Keys,
		Models:       means.Models,
		Session:      sess.Name,
		Person:       sess.Person,
		SessionToken: means.Token,
		MCP:          means.MCP,
		Holder:       means.Holder,
	})
}

// LibraryRoot is the folder a backend reads the library skills of session from, made ready; it is empty when the session has none.
func LibraryRoot(log *slog.Logger, statePath, session string) string {
	return skillview.EnsureProjectionRoot(log, statePath, session)
}

func learnedHomeOf(dir string) string {
	if dir == "" || skills.LinkedLearnedDir(dir) != "" {
		return ""
	}
	return skills.LearnedHome(dir)
}
