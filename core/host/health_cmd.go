package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
)

const healthName = "health"

func healthNode(source *healthSource) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(healthName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		snapshot, err := source.run(ctx, in.Bool(HealthParamDeep), in.Get(HealthParamOrigin), in.Bool(HealthParamWatch))
		if err != nil {
			return contracts.Result{}, err
		}
		raw, encodeErr := health.Encode(snapshot)
		return cli.Data(string(raw), encodeErr)
	}).Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Reach(contracts.UIReachAll()).
		Param(HealthParamDeep, clitext.CmdParamHealthDeep, false).
		Param(HealthParamOrigin, clitext.CmdParamHealthRepo, false).
		Param(HealthParamWatch, clitext.CmdParamHealthWatch, false).
		Param(HealthParamQuiet, clitext.CmdParamHealthQuiet, false), nil
}

// Parameter names of the health command, shared by its declaration, the client parser and the daemon call.
const (
	HealthParamDeep  = "deep"
	HealthParamWatch = "watch"
	HealthParamQuiet = "quiet"
)

// ParseHealth analyses the health arguments against the declaration of the health command, without any daemon state.
func ParseHealth(messages *clitext.Messages, args []string) (contracts.Input, error) {
	node, err := healthNode(nil)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{healthName}, cli.BareSwitches(args, HealthParamDeep, HealthParamWatch, HealthParamQuiet)...))
	return input, err
}
