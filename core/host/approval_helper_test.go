package host

import (
	"context"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func newTestApprovalTable(warn io.Writer) *approvalTable {
	return newApprovalTable(warn, newRegistry(newHostMessages().cliMessages))
}

func buildTestRegistry(ctx context.Context, deps Deps, options Options, hostState *state.State, sup *supervisor.Supervisor, instID string, extra []contracts.Cmd, approvals *approvalTable, sessions *sessionTable) (*cli.Registry, hostDeps, error) {
	built, err := buildRegistry(ctx, deps, options, hostState, sup, instID, extra, approvals.reg, approvals, sessions)
	return approvals.reg, built, err
}
