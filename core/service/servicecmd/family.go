// Package servicecmd declares the service commands: the ones a running daemon answers and the ones the local client runs on the installed service.
package servicecmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/service"
)

const familyName = "service"

// Needs is what the service family receives from the daemon that mounts it.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Daemon   service.Daemon
}

type commands struct{ Needs }

// Family returns the service family, whose leaves restart or rebuild the running daemon.
func Family(needs Needs) (command.FamilyNode, error) {
	run := commands{needs}
	var failures []error
	node := command.Family(
		cli.TreeName(familyName, &failures), contracts.RoleOperator,
		command.Leaf(cli.TreeName("restart", &failures), contracts.EffectAdmin, run.restart).Restarts(true),
		updateLeaf(run.update, &failures),
	).Access(familyName)
	if err := errors.Join(failures...); err != nil {
		return command.FamilyNode{}, err
	}
	return node, nil
}

func (c commands) restart(ctx context.Context, _ command.Input) (contracts.Result, error) {
	if err := c.Daemon.Restart(ctx); err != nil {
		return contracts.Result{}, c.failure(err, clitext.HostServiceRestartFailed, clitext.Params{})
	}
	return c.told(clitext.HostServiceRestarting, nil)
}

func (c commands) update(ctx context.Context, input command.Input) (contracts.Result, error) {
	version, err := service.Rebuild(ctx, c.Daemon, !input.Bool(ParamNoPull))
	if stuck, built := errors.AsType[*service.RestartError](err); built {
		return contracts.Result{}, c.stuck(stuck)
	}
	if err != nil {
		return contracts.Result{}, c.failure(err, clitext.HostServiceUpdateFailed, clitext.Params{})
	}
	if version == "" {
		return c.told(clitext.HostServiceRebuiltUnnamed, nil)
	}
	return c.told(clitext.HostServiceRebuilt, clitext.Params{clitext.ParamVersion: version})
}

func (c commands) stuck(stuck *service.RestartError) error {
	if stuck.Version == "" {
		return c.failure(stuck.Err, clitext.HostServiceRebuildUnnamedFailed, clitext.Params{})
	}
	return c.failure(stuck.Err, clitext.HostServiceRebuildFailed, clitext.Params{clitext.ParamVersion: stuck.Version})
}

func (c commands) failure(cause error, key clitext.Key, params clitext.Params) error {
	return c.Messages.CausedFailure(c.Language(), cause, key, params)
}

func (c commands) told(key clitext.Key, params clitext.Params) (contracts.Result, error) {
	text, err := c.Messages.Text(c.Language(), key, params)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(text), nil
}
