package manager

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// ServiceBuildTimeout bounds the build of the daemon binary during a service update.
const ServiceBuildTimeout = 5 * time.Minute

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
	pull := !input.Bool("no-pull")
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
