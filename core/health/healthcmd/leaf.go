// Package healthcmd declares the health command: it asks the daemon for its checks and answers their encoded snapshot.
package healthcmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
)

// Name is the word the command is called by.
const Name = "health"

// Parameters of the health command, shared by its declaration, the client that parses them and the call it sends to the daemon.
const (
	ParamDeep   = "deep"
	ParamWatch  = "watch"
	ParamQuiet  = "quiet"
	ParamOrigin = "repo"
)

// Check answers one health question.
type Check func(ctx context.Context, request healthcheck.Request) (health.Snapshot, error)

// Leaf declares the health command, answered by check.
func Leaf(check Check) (command.LeafNode, error) {
	name, err := command.ParseName(Name)
	if err != nil {
		return command.LeafNode{}, err
	}
	return command.Leaf(name, contracts.EffectRead, check.run).
		Core(true).Role(contracts.RoleViewer).Sessions(command.SessionReads).Reach(contracts.UIReachAll()).
		Param(ParamDeep, clitext.CmdParamHealthDeep, false).
		Param(ParamOrigin, clitext.CmdParamHealthRepo, false).
		Param(ParamWatch, clitext.CmdParamHealthWatch, false).
		Param(ParamQuiet, clitext.CmdParamHealthQuiet, false), nil
}

func (c Check) run(ctx context.Context, in command.Input) (contracts.Result, error) {
	snapshot, err := c(ctx, healthcheck.Request{Deep: in.Bool(ParamDeep), Watching: in.Bool(ParamWatch), Origin: in.Get(ParamOrigin)})
	if err != nil {
		return contracts.Result{}, err
	}
	raw, err := health.Encode(snapshot)
	return cli.Data(string(raw), err)
}

// Parse reads the arguments of the health command against its declaration, without any daemon.
func Parse(messages *clitext.Messages, args []string) (command.Input, error) {
	leaf, err := Leaf(nil)
	if err != nil {
		return command.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, leaf, append([]string{Name}, cli.BareSwitches(args, ParamDeep, ParamWatch, ParamQuiet)...))
	return input, err
}
