package host

import (
	"context"
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func (c *ciLoop) prChecks(ctx context.Context, name string, forge contracts.Forge, pull contracts.PullRequest) (contracts.ChecksState, bool) {
	if forge == nil {
		slog.Warn("session pull request checks not read, no forge", "session", name)
		return contracts.ChecksUnknown, false
	}
	ctx, cancel := context.WithTimeout(ctx, c.forgeLimit)
	defer cancel()
	source, ok := forge.(contracts.RequiredChecksSource)
	if !ok {
		checks, complete, err := c.checks(ctx, forge, pull)
		if err != nil {
			slog.Warn("session pull request checks not summarized", "session", name, "err", err)
			return contracts.ChecksUnknown, false
		}
		if !complete {
			slog.Warn("session pull request checks not summarized", "session", name, "complete", false)
			return contracts.ChecksUnknown, contracts.SummarizeChecks(checks) == contracts.ChecksFailed
		}
		return contracts.SummarizeChecks(checks), false
	}
	branch, err := contracts.ParseBranchName(pull.Base)
	if err != nil {
		slog.Warn("session pull request base not read", "session", name, "err", err)
		return contracts.ChecksUnknown, false
	}
	required, requiredErr := source.RequiredChecks(ctx, pull.Ref.Repo(), branch)
	if requiredErr != nil {
		slog.Warn("session pull request requirements not read", "session", name, "err", requiredErr)
	}
	if errors.Is(requiredErr, contracts.ErrRequiredChecksUnknown) {
		return contracts.ChecksPending, false
	}
	checks, complete, err := c.checks(ctx, forge, pull)
	if err != nil {
		slog.Warn("session pull request checks not summarized", "session", name, "err", err)
		return contracts.ChecksUnknown, false
	}
	if !complete {
		slog.Warn("session pull request checks not summarized", "session", name, "complete", false)
		return contracts.ChecksUnknown, requiredState(checks, required, requiredErr) == contracts.ChecksFailed
	}
	return requiredState(checks, required, requiredErr), false
}

func requiredState(checks []contracts.Check, required []contracts.RequiredCheck, requiredErr error) contracts.ChecksState {
	if requiredErr == nil && len(required) == 0 {
		return contracts.SummarizeChecks(checks)
	}
	summary, err := contracts.SummarizeRequiredChecks(checks, required, requiredErr)
	if err != nil || summary.Cause != nil {
		return contracts.ChecksUnknown
	}
	return summary.State
}
