package manager

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// ServiceBuildTimeout bounds the build of the daemon binary during a service update.
const ServiceBuildTimeout = 5 * time.Minute

const serviceFamily = "service"

// ServiceFamily returns the service family of the command tree, whose leaves restart or rebuild the daemon through the Handler.
func (h *Handler) ServiceFamily() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(serviceFamily), contracts.RoleOperator,
		contracts.Leaf(name("restart"), contracts.EffectAdmin, h.serviceRestartRun).Restarts(true),
		ServiceUpdateLeaf(h.serviceUpdateRun, &failures),
	).Access(serviceFamily)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

// ServiceParamNoPull is the flag of service update that builds the sources as they are.
const ServiceParamNoPull = "no-pull"

// ServiceUpdateLeaf declares service update, the one declaration of its flags for the daemon and for the local CLI.
func ServiceUpdateLeaf(run func(context.Context, contracts.Input) (contracts.Result, error), failures *[]error) contracts.LeafNode {
	return contracts.Leaf(cli.TreeName("update", failures), contracts.EffectAdmin, run).Restarts(true).Bound(ServiceBuildTimeout).
		Param(ServiceParamNoPull, clitext.CmdParamServiceUpdateNoPull, false)
}

func (h *Handler) serviceRestartRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	if h.up == nil {
		return contracts.Result{}, ErrServiceControlUnavailable
	}
	if err := h.up.Restart(ctx); err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostServiceRestartFailed, clitext.Params{}, err)
	}
	return contracts.DataResult(h.text(clitext.HostServiceRestarting, nil)), nil
}

func (h *Handler) serviceUpdateRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if h.up == nil {
		return contracts.Result{}, ErrServiceControlUnavailable
	}
	pull := !input.Bool(ServiceParamNoPull)
	version, err := h.up.Build(ctx, pull)
	if err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostServiceUpdateFailed, clitext.Params{}, err)
	}
	if err := h.up.Restart(ctx); err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostServiceRebuildFailed, clitext.Params{clitext.ParamVersion: version}, err)
	}
	reported := version
	if reported == "" {
		reported = "(unknown)"
	}
	return contracts.DataResult(h.text(clitext.HostServiceRebuilt, clitext.Params{clitext.ParamVersion: reported})), nil
}
