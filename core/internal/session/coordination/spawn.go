package coordination

import (
	"context"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const maxNameProbes = 100

type assignment struct {
	from       Session
	parent     string
	agent      string
	task       string
	runtime    workerRuntime
	approvals  string
	beforeSeed func(worker string) error
}

func (c *Coordinator) spawn(ctx context.Context, work assignment) (string, error) {
	if err := c.requireCleanSource(ctx, work.from); err != nil {
		return "", err
	}
	granted, err := c.Postures.Grant(work.from.Approvals, work.approvals)
	if err != nil {
		return "", c.failure(err, clitext.CoordinationWrap)
	}
	work.approvals = granted
	worker, err := c.freeName(ctx, work.from, work.from.Name+"-"+work.agent)
	if err != nil {
		return "", c.failure(err, clitext.CoordinationWrap)
	}
	if err := c.checkPosture(worker, work); err != nil {
		return "", c.failure(err, clitext.CoordinationWrap)
	}
	base, err := c.branchOf(ctx, work.from)
	if err != nil {
		return "", c.failure(err, clitext.CoordinationWrap)
	}
	c.cohorts.unmarkOrphan(worker)
	if err := c.Sessions.Create(ctx, Worker{
		Name:    worker,
		Project: work.from.Project,
		Cmd:     work.runtime.cmd,
		Agent:   work.agent,
		Base:    base,
		Parent:  work.parent,
		Vendor:  work.runtime.vendor,
		Model:   work.runtime.model,
	}); err != nil {
		return "", c.Messages.CausedFailure(i18n.English, err, clitext.CoordinationCreate, clitext.Params{clitext.ParamName: worker})
	}
	if err := c.start(ctx, worker, work); err != nil {
		return "", c.failure(c.abandon(ctx, worker, err), clitext.CoordinationWrap)
	}
	return worker, nil
}

func (c *Coordinator) requireCleanSource(ctx context.Context, from Session) error {
	if from.Worktree == "" {
		return c.failure(&noIsolatedWorktreeError{Session: from.Name}, clitext.CoordinationWrap)
	}
	return c.requireCommitted(ctx, from, roleSession, operation{wrap: clitext.CoordinationWrap, refused: clitext.CoordinationRefused})
}

func (c *Coordinator) freeName(ctx context.Context, from Session, base string) (string, error) {
	name := base
	for attempt := 2; ; attempt++ {
		taken, err := c.Worktrees.BranchExists(ctx, from.Worktree, c.Worktrees.Branch(name))
		if err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
		if attempt > maxNameProbes {
			return "", &freeNameExhaustedError{Base: base, Tries: maxNameProbes}
		}
		name = fmt.Sprintf("%s-%d", base, attempt)
	}
}

func (c *Coordinator) checkPosture(worker string, work assignment) error {
	if work.approvals == "" {
		return nil
	}
	return c.Postures.Check(worker, work.runtime.backend, work.approvals)
}

func (c *Coordinator) start(ctx context.Context, worker string, work assignment) error {
	if work.beforeSeed != nil {
		if err := work.beforeSeed(worker); err != nil {
			return err
		}
	}
	if err := c.recheckPosture(work); err != nil {
		return err
	}
	if work.approvals != "" {
		if err := c.Postures.Set(ctx, worker, work.approvals); err != nil {
			return err
		}
	}
	if !c.deliver(ctx, worker, work.task, briefFrom(work.parent)) {
		return &seedTimedOutError{Session: worker}
	}
	return nil
}

func (c *Coordinator) recheckPosture(work assignment) error {
	current, found := c.find(work.from.Name)
	if !found {
		return &missingSessionError{Role: roleLead, Name: work.from.Name}
	}
	return c.Postures.Allow(current.Approvals, work.approvals)
}

func (c *Coordinator) abandon(ctx context.Context, worker string, cause error) error {
	err := c.Sessions.Abandon(context.WithoutCancel(ctx), worker)
	if err == nil {
		return cause
	}
	orphan, _ := c.find(worker)
	c.cohorts.markOrphan(worker, orphan.Incarnation)
	return &OrphanedSessionError{Session: worker, seed: cause, rollback: err}
}
