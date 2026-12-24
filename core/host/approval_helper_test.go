package host

import (
	"context"
	"io"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func newApprovalTableWithNoMountedLeaf(warn io.Writer) *approvalTable {
	return newApprovalTableIn(testLanguage(), warn)
}

func buildTestRegistry(ctx context.Context, options Options, hostState *state.State, sup *supervisor.Supervisor, extra []ContributedFamily, approvals *approvalTable, sessions *sessionTable) (*cli.Registry, hostDeps, error) {
	built, err := buildRegistry(ctx, Deps{}, options, hostState, sup, "", extra, approvals.reg, approvals, sessions)
	return approvals.reg, built, err
}

func newApprovalTableIn(lang languageSource, warn io.Writer) *approvalTable {
	return newApprovalTable(clitext.NewMessages(), lang, warn, newRegistry(clitext.NewMessages()))
}
