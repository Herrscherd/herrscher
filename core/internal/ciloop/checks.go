package ciloop

import (
	"context"
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const checksPageLimit = 5

type redCheck struct {
	check    contracts.Check
	log      string
	found    bool
	failed   int
	total    int
	complete bool
}

// Red describes the red checks of a pull request head: Check is the name of the first failed check, and Failed and Total count the failed checks and all checks when Counted is true.
type Red struct {
	Check   string
	Failed  int
	Total   int
	Counted bool
}

func (r redCheck) report() Red {
	return Red{Check: r.check.Name, Failed: r.failed, Total: r.total, Counted: r.complete}
}

func (l *Loop) checksState(ctx context.Context, turn exchange) (contracts.ChecksState, bool) {
	if turn.client == nil {
		slog.Warn("session pull request checks not read, no forge", "session", turn.session)
		return contracts.ChecksUnknown, false
	}
	ctx, cancel := context.WithTimeout(ctx, l.needs.Limit)
	defer cancel()
	summarize, standing := summaryOf(ctx, turn)
	if summarize == nil {
		return standing, false
	}
	checks, complete, err := readPages(ctx, turn.client, turn.pull)
	if err != nil {
		slog.Warn("session pull request checks not summarized", "session", turn.session, "err", err)
		return contracts.ChecksUnknown, false
	}
	if !complete {
		slog.Warn("session pull request checks not summarized", "session", turn.session, "complete", false)
		return contracts.ChecksUnknown, summarize(checks) == contracts.ChecksFailed
	}
	return summarize(checks), false
}

func summaryOf(ctx context.Context, turn exchange) (func([]contracts.Check) contracts.ChecksState, contracts.ChecksState) {
	source, ok := turn.client.(contracts.RequiredChecksSource)
	if !ok {
		return contracts.SummarizeChecks, contracts.ChecksUnknown
	}
	branch, err := contracts.ParseBranchName(turn.pull.Base)
	if err != nil {
		slog.Warn("session pull request base not read", "session", turn.session, "err", err)
		return nil, contracts.ChecksUnknown
	}
	required, err := source.RequiredChecks(ctx, turn.pull.Ref.Repo(), branch)
	if err != nil {
		slog.Warn("session pull request requirements not read", "session", turn.session, "err", err)
	}
	if errors.Is(err, contracts.ErrRequiredChecksUnknown) {
		return nil, contracts.ChecksPending
	}
	return func(checks []contracts.Check) contracts.ChecksState {
		return requiredState(checks, required, err)
	}, contracts.ChecksUnknown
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

func findRedCheck(ctx context.Context, client contracts.Forge, pull contracts.PullRequest) (redCheck, error) {
	checks, complete, err := readPages(ctx, client, pull)
	if err != nil {
		return redCheck{}, err
	}
	failure := redCheck{total: len(checks), complete: complete}
	first := -1
	for index := range checks {
		if contracts.SummarizeChecks([]contracts.Check{checks[index]}) != contracts.ChecksFailed {
			continue
		}
		failure.failed++
		if first < 0 {
			first = index
		}
	}
	if first < 0 {
		return failure, nil
	}
	found := withLog(ctx, client, checks[first])
	found.failed, found.total, found.complete = failure.failed, failure.total, failure.complete
	return found, nil
}

func withLog(ctx context.Context, client contracts.Forge, check contracts.Check) redCheck {
	failure := redCheck{check: check, found: true}
	if check.Job == nil {
		return failure
	}
	raw, err := client.JobLog(ctx, *check.Job, LogTailBytes)
	if err != nil {
		slog.Warn("session ci job log not read", "check", check.Name, "err", err)
		return failure
	}
	failure.log = string(raw)
	return failure
}

func readPages(ctx context.Context, client contracts.Forge, pull contracts.PullRequest) ([]contracts.Check, bool, error) {
	var all []contracts.Check
	var cursor contracts.PageCursor
	for range checksPageLimit {
		page, err := client.Checks(ctx, pull.Ref.Repo(), pull.HeadSHA, contracts.PageRequest{Cursor: cursor})
		if err != nil {
			return nil, false, err
		}
		all = append(all, page.Items...)
		if page.Next == "" {
			return all, true, nil
		}
		cursor = page.Next
	}
	return all, false, nil
}
