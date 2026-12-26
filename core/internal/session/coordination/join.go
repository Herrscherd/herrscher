package coordination

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

// Seal fixes how many workers a lead expects before its cohort is complete. It returns the lead.
func (c *Coordinator) Seal(_ context.Context, req contracts.SealRequest) (string, error) {
	sessions := c.Sessions.All()
	if _, found := named(sessions, req.FromSession); !found {
		return "", c.failure(&missingSessionError{Role: roleLead, Name: req.FromSession}, clitext.SealWrap)
	}
	if req.Expected <= 0 {
		return "", errSealExpectedPositive
	}
	if cohort := c.cohorts.size(sessions, req.FromSession); req.Expected < cohort {
		return "", c.failure(&sealBelowCohortError{Expected: req.Expected, Cohort: cohort}, clitext.SealRefused)
	}
	c.cohorts.seal(req.FromSession, req.Expected)
	return req.FromSession, nil
}

// Report tells the lead of a worker that its work is committed, with where the cohort stands, and marks the worker as done. It
// returns the lead.
func (c *Coordinator) Report(ctx context.Context, req contracts.ReportRequest) (string, error) {
	sessions := c.Sessions.All()
	worker, found := named(sessions, req.FromSession)
	if !found {
		return "", c.failure(&unknownWorkerError{Name: req.FromSession}, clitext.ReportWrap)
	}
	if c.cohorts.holdsOrphan(worker.Name, worker.Incarnation) {
		return "", c.failure(&OrphanReportError{Session: worker.Name}, clitext.ReportWrap)
	}
	if worker.Parent == "" {
		return "", c.failure(&noParentError{Session: worker.Name}, clitext.ReportWrap)
	}
	if err := c.requireCommitted(ctx, worker, roleSession, operation{wrap: clitext.ReportWrap, refused: clitext.ReportRefused}); err != nil {
		return "", err
	}
	lead, found := named(sessions, worker.Parent)
	if !found {
		return "", c.failure(&missingSessionError{Role: roleParent, Name: worker.Parent}, clitext.ReportWrap)
	}
	branch, err := c.branchOf(ctx, worker)
	if err != nil {
		return "", c.failure(err, clitext.ReportWrap)
	}
	leave, err := c.cohorts.deliveryTo(lead.Name).enter(ctx)
	if err != nil {
		return "", c.failure(&deliveryTimeoutError{Role: roleParent, Name: lead.Name}, clitext.ReportWrap)
	}
	defer leave()

	standing := c.cohorts.report(lead.Name, worker.Name)
	if !standing.sealed {
		standing.expected = c.cohorts.size(sessions, lead.Name)
	}
	text := c.reportText(lead, clitext.Params{
		clitext.ParamWorker:  worker.Name,
		clitext.ParamBranch:  branch,
		clitext.ParamDone:    standing.done,
		clitext.ParamTotal:   standing.expected,
		clitext.ParamSummary: req.Summary,
	}, standing)
	if !c.deliver(ctx, lead.Name, text, messageFrom(worker.Name, exchange.Report)) {
		if !standing.again {
			c.cohorts.takeBackReport(lead.Name, worker.Name)
		}
		return "", c.failure(&deliveryTimeoutError{Role: roleParent, Name: lead.Name}, clitext.ReportWrap)
	}
	c.Sessions.MarkDone(worker.Name)
	return lead.Name, nil
}

func (c *Coordinator) reportText(lead Session, params clitext.Params, standing tally) string {
	switch {
	case standing.done < standing.expected:
		return c.Messages.Line(lead.Language, clitext.CoordinationReport, params)
	case standing.sealed:
		return c.Messages.Line(lead.Language, clitext.CoordinationReportComplete, params)
	default:
		return c.Messages.Line(lead.Language, clitext.CoordinationReportAllDelivered, params)
	}
}

// Merge merges the branch of a worker into the one of its lead, and tells the lead how it ended. One merge runs at a time. It
// returns the lead.
func (c *Coordinator) Merge(ctx context.Context, req contracts.MergeRequest) (string, error) {
	leave, err := c.merging.enter(ctx)
	if err != nil {
		return "", err
	}
	defer leave()
	lead, worker, err := c.mergeSides(ctx, req)
	if err != nil {
		return "", err
	}
	branch, err := c.branchOf(ctx, worker)
	if err != nil {
		return "", c.failure(err, clitext.MergeWrap)
	}
	merge, err := c.Worktrees.Merge(ctx, lead.Worktree, branch)
	if err != nil {
		return "", c.failure(err, clitext.MergeWrap)
	}
	if !c.deliver(ctx, lead.Name, c.mergeText(lead, worker.Name, merge), messageFrom(worker.Name, exchange.Merge)) {
		return "", c.failure(&deliveryTimeoutError{Role: roleLead, Name: lead.Name}, clitext.MergeWrap)
	}
	return lead.Name, nil
}

func (c *Coordinator) mergeSides(ctx context.Context, req contracts.MergeRequest) (Session, Session, error) {
	sessions := c.Sessions.All()
	lead, found := named(sessions, req.FromSession)
	if !found {
		return Session{}, Session{}, c.failure(&missingSessionError{Role: roleLead, Name: req.FromSession}, clitext.MergeWrap)
	}
	worker, found := named(sessions, req.Worker)
	if !found {
		return Session{}, Session{}, c.failure(&missingSessionError{Role: roleWorker, Name: req.Worker}, clitext.MergeWrap)
	}
	if worker.Parent != lead.Name {
		return Session{}, Session{}, c.failure(&notAWorkerError{Worker: worker.Name, Lead: lead.Name}, clitext.MergeRefused)
	}
	merging := operation{wrap: clitext.MergeWrap, refused: clitext.MergeRefused}
	if err := c.requireCommitted(ctx, worker, roleWorker, merging); err != nil {
		return Session{}, Session{}, err
	}
	if err := c.requireCommitted(ctx, lead, roleLead, merging); err != nil {
		return Session{}, Session{}, err
	}
	return lead, worker, nil
}

func (c *Coordinator) mergeText(lead Session, worker string, merge Merge) string {
	switch merge.Outcome {
	case MergeUpToDate:
		return c.Messages.Line(lead.Language, clitext.CoordinationMergeUpToDate, clitext.Params{clitext.ParamWorker: worker, clitext.ParamLead: lead.Name})
	case MergeConflict:
		return c.Messages.Line(lead.Language, clitext.CoordinationMergeConflict, clitext.Params{clitext.ParamWorker: worker, clitext.ParamConflicts: strings.Join(merge.Conflicts, ", ")})
	case MergeApplied:
		return c.Messages.Line(lead.Language, clitext.CoordinationMergeApplied, clitext.Params{clitext.ParamWorker: worker, clitext.ParamLead: lead.Name})
	}
	return ""
}
