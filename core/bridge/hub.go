package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/identity"
	"github.com/Herrscherd/herrscher/core/internal/control"
)

const hubDialWindow = 10 * time.Second

const hubDialInterval = 100 * time.Millisecond

func dialHub(ctx context.Context, path string) (*control.Conn, error) {
	deadline := time.Now().Add(hubDialWindow)
	for {
		conn, err := control.DialContext(ctx, path)
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("dial hub socket %s: %w", path, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(hubDialInterval):
		}
	}
}

func runHub(parent context.Context, newBackend BackendFactory, orch memory.Orchestrator, opts Options) error {
	opts.Log = orStderr(opts.Log)
	ctx, endHub := context.WithCancel(parent)
	defer endHub()
	backend, err := newBackend(opts.Channel)
	if err != nil {
		return fmt.Errorf("backend: %w", err)
	}
	defer closeAndWarn(opts.Log, backend)

	conn, err := dialHub(ctx, opts.HubSocket)
	if err != nil {
		return err
	}
	defer closeAndWarn(opts.Log, conn)

	ctrl := &turnController{}
	approvals := newApprovalChannel(opts.Log, conn.Write, opts.ApprovalWait)
	events := make(chan contracts.Event)
	scanErr := make(chan error, 1)
	go func() {
		defer close(events)
		defer endHub()
		scanErr <- conn.Scan(func(event contracts.Event) error {
			if event.Body.Type() == contracts.EventInterrupt {
				ctrl.interrupt()
				return nil
			}
			if approvals.deliver(event) {
				return nil
			}
			select {
			case events <- event:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}
	learned := opts.Skills.projectLearned(ctx, opts.Log, orch, cwd)
	var pin *scopePin
	if opts.Scope != nil && !opts.ProjectPinned {
		pin = &scopePin{resolve: opts.Scope, current: opts.LaunchProject, agent: opts.MemoryAgent, orch: orch, allowed: opts.CanPin, governed: opts.Governed}
	}
	skill := newSkillSession(opts.Log, backend, cwd, opts.Budgets, opts.Skills)
	skill.learned = learned
	runHubTurnsCtl(ctx, events, conn, backend, orch, ctrl,
		affordances{log: opts.Log, roster: opts.Roster, caps: opts.Capabilities, selfTools: opts.SelfToolsBytes, user: identity.FromDir(ctx, cwd, forgeport.IdentityKey()), outbox: outboundSettings{root: opts.OutboxRoot, session: opts.Channel, maxBytes: opts.OutboundMaxBytes}, approvals: approvals, ledger: newContextLedger(opts.ContextDelta), skillSess: skill, mcpCalls: opts.MCPCalls, messages: skill.messages, memoryBudget: opts.Budgets.recallReader(skill.messages), stable: opts.StablePrefix, lastTurn: &turnSizes{}, workdir: cwd}, pin)
	if err := parent.Err(); err != nil {
		return err
	}
	return reportControlScan(opts.Log, <-scanErr)
}

func reportControlScan(log *slog.Logger, err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
		return nil
	}
	log.Warn("hub control socket read failed", "err", err)
	return fmt.Errorf("hub control socket: %w", err)
}
