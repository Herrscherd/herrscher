package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
)

const healthFamily = "health"

func mountHealth(reg *cli.Registry, source *healthSource) error {
	leaf, err := healthNode(source)
	if err != nil {
		return err
	}
	return reg.Mount(contracts.Native(), leaf)
}

func healthNode(source *healthSource) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(healthFamily)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		snapshot, err := source.run(ctx, in.Bool(healthParamDeep), in.Get(healthParamOrigin), in.Bool(healthParamWatch))
		if err != nil {
			return contracts.Result{}, err
		}
		raw, encodeErr := health.Encode(snapshot)
		return cli.Data(string(raw), encodeErr)
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Stewards(contracts.SessionAll).Reach(contracts.UIReachAll()).
		Param(healthParamDeep, clitext.CmdHelpHealthDeep, false).
		Param(healthParamOrigin, clitext.CmdHelpHealthRepo, false).
		Param(healthParamWatch, clitext.CmdHelpHealthWatch, false), nil
}

const (
	healthParamDeep  = "deep"
	healthParamWatch = "watch"
)
