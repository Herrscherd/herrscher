package host

import (
	"context"
	"errors"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/vault"
)

// NewRegistry builds the operator CLI registry: it loads its own state +
// supervisor (the operator invocation is a short-lived process) and registers
// the session/service handler's commands. The returned registry dispatches argv
// (see core/cli).
//
// It takes every built gateway set rather than one, for the same reason RunHub
// does: which admin a session channel is minted on is a question about the set:
// the home's owner for a normal session, the terminal gateway for a
// terminal-only one. One set can only ever answer the first.
func NewRegistry(ctx context.Context, messages *clitext.Messages, gws []Deps, options Options) (*cli.Registry, error) {
	options.sshVersion = runner.NewSSHVersion()
	options.sessionSocket = daemonlink.NamedSocket()
	lang := options.operatorLanguage()
	hostState, err := loadOperatorState(options)
	if err != nil {
		return nil, errortext.Localize(messages, lang, err)
	}
	if options.DefaultGateways == nil {
		options.DefaultGateways = kindsOf(gws)
	}
	var seed *home.Ref
	if options.Home != nil {
		seed = &home.Ref{ID: options.Home.ID, Type: options.Home.Type}
	}
	hostState.ApplyDefaults(seed, options.Workspace, options.Source)

	instID, err := operatorInstanceID(messages, options, hostState)
	unset, instanceUnset := errors.AsType[*instance.UnsetError](err)
	if err != nil && !instanceUnset {
		return nil, errortext.Localize(messages, lang, err)
	}

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	cfg, err := loadHubConfig(messages, options.ConfigPath)
	if err != nil {
		return nil, err
	}
	options.workspaces = agenttools.Workspaces(envx.Getenv, cfg)
	options.gatewayKinds = kindsOf(gws)
	options.pluginWrites = pluginwrites.Resolve(envx.Getenv, cfg).Policy
	reg := commandregistry.New(messages)
	sessions := newSessionTable(tableNeeds{
		messages: messages,
		language: options.live.Get,
		store:    hostState,
		keeper:   mcpregistry.NewKeeper(vault.DefaultDir()),
		memories: options.memorySource(messages),
	})
	approvals := newApprovals(messages, options.languageSource(), options.Warnings, hostState, sessions, reg.Index())
	err = buildRegistry(ctx, registryAssembly{
		admins:    channelAdminsOf(gws, hostState.Home, gatewayCutOf(hostState)),
		options:   options,
		store:     hostState,
		instID:    instID,
		registry:  reg,
		approvals: approvals,
		sessions:  sessions,
		line:      offlineLine{},
		bridges:   func(*provision.Desk) supervisor.Needs { return operatorBridges(self, options) },
	})
	if err != nil {
		return nil, err
	}
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		return nil, err
	}
	if err := reg.Index().Check(texts); err != nil {
		return nil, err
	}
	if err := roleRefusals().Check(reg.Index()); err != nil {
		return nil, err
	}
	if instanceUnset {
		refuseSessionWritesWithoutInstance(reg, errortext.Localize(messages, lang, unset))
	}
	forwardDaemonOwnedCommands(reg, options.Runtime, instID, forwarderFor(options.Runtime), options.OwnsState)
	return reg, nil
}

func loadOperatorState(options Options) (*state.State, error) {
	if options.OwnsState {
		return state.LoadState(options.StatePath)
	}
	return state.ReadState(options.StatePath)
}

func refuseSessionWritesWithoutInstance(reg *cli.Registry, refusal error) {
	reg.Intercept([]string{nsSession}, func(facts command.Facts, next cli.Runner) cli.Runner {
		if facts.Effect == contracts.EffectRead {
			return next
		}
		return func(context.Context, command.Input) (contracts.Result, error) {
			return contracts.Result{}, refusal
		}
	})
}

func (options Options) configuredLanguage() func() (string, error) {
	path := configPathOr(options.ConfigPath)
	return func() (string, error) {
		cfg, err := config.Load(path)
		if err != nil {
			return "", err
		}
		return language.Setting(cfg.Language), nil
	}
}

func (options Options) backendEnabled() func(vendor string) (bool, error) {
	path := configPathOr(options.ConfigPath)
	return func(vendor string) (bool, error) {
		cfg, err := config.Load(path)
		if err != nil {
			return false, err
		}
		return cfg.BackendEnabled(vendor), nil
	}
}
