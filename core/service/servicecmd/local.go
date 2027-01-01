package servicecmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/service"
)

// The parameter names of the service commands.
const (
	ParamNoPull     = "no-pull"
	ParamHealthAddr = "health-addr"
	ParamEnvFile    = "env-file"
	ParamCmd        = "cmd"
	ParamSource     = "source"
)

const (
	installName = "install"
	updateName  = "update"
)

// ParseLocal analyses the arguments of a local service command against its declaration, without any daemon.
func ParseLocal(messages *clitext.Messages, name string, args []string) (command.Input, error) {
	var failures []error
	leaf := localLeaf(name, &failures)
	if err := errors.Join(failures...); err != nil {
		return command.Input{}, err
	}
	return cli.ParseLeaf(messages, familyName, name, leaf, args)
}

func localLeaf(name string, failures *[]error) command.LeafNode {
	if name == updateName {
		return updateLeaf(cli.ParseOnly, failures).ValueParam(ParamSource, clitext.ServiceFlagSource, false)
	}
	leaf := command.Leaf(cli.TreeName(name, failures), contracts.EffectAdmin, cli.ParseOnly).
		ValueParam(ParamHealthAddr, clitext.ServiceFlagHealthAddr, false).
		ValueParam(ParamEnvFile, clitext.ServiceFlagEnvFile, false)
	if name == installName {
		return leaf.ValueParam(ParamCmd, clitext.ServiceFlagCmd, false)
	}
	return leaf
}

func updateLeaf(run func(context.Context, command.Input) (contracts.Result, error), failures *[]error) command.LeafNode {
	return command.Leaf(cli.TreeName(updateName, failures), contracts.EffectAdmin, run).Restarts(true).Bound(service.BuildTimeout).
		Param(ParamNoPull, clitext.CmdParamServiceUpdateNoPull, false)
}
