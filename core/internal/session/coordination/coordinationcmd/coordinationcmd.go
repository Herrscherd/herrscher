// Package coordinationcmd declares the commands an agent session runs to work with others: it reads their arguments, asks the
// coordinator, and tells the session that called how it ended.
package coordinationcmd

import (
	"context"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbDelegate = "delegate"
	verbFanout   = "fanout"
	verbRoute    = "route"
	verbSeal     = "seal"
	verbMerge    = "merge"
	verbDone     = "done"
	verbRelay    = "relay"

	paramAgent     = "agent"
	paramTask      = "task"
	paramRole      = "role"
	paramWorker    = "worker"
	paramExpected  = "expected"
	paramApprovals = "approvals"
	paramSummary   = "summary"
)

var (
	errNoCaller       = localized.NewSentinel(clitext.HostFaultCoordinationNoCaller, "this command runs from an agent session: the session that calls it is the lead or the worker it speaks for")
	errExpectedNumber = localized.NewSentinel(clitext.HostFaultCoordinationExpect, "--expected must be a whole number of workers")
)

// Coordinator is what the commands ask of the domain. Route answers the agent it chose, then the session it opened.
type Coordinator interface {
	DelegateWithPosture(ctx context.Context, req gateway.DelegateRequest, approvals string) (string, error)
	FanOut(ctx context.Context, req gateway.FanOutRequest) ([]string, error)
	Route(ctx context.Context, req gateway.RouteRequest) (string, string, error)
	Seal(ctx context.Context, req gateway.SealRequest) (string, error)
	Merge(ctx context.Context, req gateway.MergeRequest) (string, error)
	Report(ctx context.Context, req gateway.ReportRequest) (string, error)
	Handoff(ctx context.Context, req gateway.HandoffRequest) (string, error)
}

// Needs is what the commands ask of their host. Coordinator refuses when none runs here, Language tells the language of a
// session, Publish shows an event in a session, WarnRefused logs a refusal with its cause, and CheckApprovals refuses an
// unknown approval mode. SpawnLimit bounds a command that opens sessions, and AnswerLimit the others.
type Needs struct {
	Messages       *clitext.Messages
	Coordinator    func() (Coordinator, error)
	Language       func(session string) i18n.Language
	Publish        func(session string, event contracts.Event)
	WarnRefused    func(session, refusal string, cause error)
	CheckApprovals func(mode string) error
	SpawnLimit     time.Duration
	AnswerLimit    time.Duration
}

// Commands returns the commands, each under the name that name gives it.
func Commands(name func(verb string) command.Name, needs Needs) []command.Command {
	opening := func(verb string, run handler) command.LeafNode {
		return needs.leaf(name(verb), needs.SpawnLimit, run)
	}
	answering := func(verb string, run handler) command.LeafNode {
		return needs.leaf(name(verb), needs.AnswerLimit, run)
	}
	return []command.Command{
		opening(verbDelegate, needs.delegate).
			Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
			Param(paramTask, clitext.CmdParamSessionCoordTask, true).
			ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
			ValueParam(paramApprovals, clitext.CmdParamSessionCreateApprovals, false),
		opening(verbFanout, needs.fanOut).
			Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
			ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false),
		opening(verbRoute, needs.route).
			Param(paramTask, clitext.CmdParamSessionCoordTask, true).
			ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false),
		answering(verbSeal, needs.seal).
			Param(paramExpected, clitext.CmdParamSessionCoordExpected, true),
		answering(verbMerge, needs.merge).
			Param(paramWorker, clitext.CmdParamSessionCoordWorker, true),
		answering(verbDone, needs.done).
			Param(paramSummary, clitext.CmdParamSessionCoordSummary, true),
		opening(verbRelay, needs.relay).
			Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
			Param(paramTask, clitext.CmdParamSessionCoordTask, true),
	}
}

type handler func(ctx context.Context, input command.Input) (string, error)

func (n Needs) leaf(name command.Name, limit time.Duration, run handler) command.LeafNode {
	return command.Leaf(name, contracts.EffectSend, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		return cli.Data(run(ctx, input))
	}).Bound(limit).Reconciled(false).Sessions(command.SessionAll).Access(authz.SessionResource)
}

func (n Needs) caller(ctx context.Context) (call, error) {
	from := authz.PrincipalFrom(ctx).Session
	if from == "" {
		return call{}, errNoCaller
	}
	coordinator, err := n.Coordinator()
	if err != nil {
		return call{}, err
	}
	return call{Needs: n, coordinator: coordinator, from: from, lang: n.Language(from)}, nil
}

func (n Needs) delegate(ctx context.Context, input command.Input) (string, error) {
	approvals := strings.TrimSpace(input.Get(paramApprovals))
	if approvals != "" {
		if err := n.CheckApprovals(approvals); err != nil {
			return "", err
		}
	}
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	agent := input.Get(paramAgent)
	worker, err := caller.coordinator.DelegateWithPosture(ctx, gateway.DelegateRequest{
		FromSession: caller.from, ToAgent: agent, Task: input.Get(paramTask), Role: input.Get(paramRole),
	}, approvals)
	if err != nil {
		refusal := caller.refuse(clitext.CoordinationDelegateRefused, err)
		caller.record(contracts.CoordinationEvent{Kind: "delegate_failed", SourceSession: caller.from, Agent: agent, Summary: refusal})
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.CoordinationDelegateRefused, nil)
	}
	caller.record(contracts.CoordinationEvent{Kind: "delegated", SourceSession: caller.from, TargetSession: worker, Agent: agent})
	return caller.routed(agent, worker), nil
}

func (n Needs) fanOut(ctx context.Context, input command.Input) (string, error) {
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	workers, err := caller.coordinator.FanOut(ctx, gateway.FanOutRequest{
		FromSession: caller.from, ToAgent: input.Get(paramAgent), Tasks: input.Rest, Role: input.Get(paramRole),
	})
	if err != nil {
		caller.refusePartly(len(workers), err)
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.CoordinationFanoutPartial, clitext.Params{clitext.ParamCount: len(workers)})
	}
	return caller.tell(n.Messages.Line(caller.lang, clitext.CoordinationLaunched, clitext.Params{
		clitext.ParamCount: len(workers), clitext.ParamWorkers: strings.Join(workers, ", "),
	})), nil
}

func (n Needs) route(ctx context.Context, input command.Input) (string, error) {
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	agent, worker, err := caller.coordinator.Route(ctx, gateway.RouteRequest{
		FromSession: caller.from, Task: input.Get(paramTask), Role: input.Get(paramRole),
	})
	if err != nil {
		caller.refuse(clitext.CoordinationRouteRefused, err)
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.CoordinationRouteRefused, nil)
	}
	return caller.tell(caller.routed(agent, worker)), nil
}

func (n Needs) seal(ctx context.Context, input command.Input) (string, error) {
	expected, err := strconv.Atoi(input.Get(paramExpected))
	if err != nil {
		return "", errExpectedNumber
	}
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	if _, err := caller.coordinator.Seal(ctx, gateway.SealRequest{FromSession: caller.from, Expected: expected}); err != nil {
		caller.refuse(clitext.SealRefused, err)
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.SealRefused, nil)
	}
	return caller.tell(n.Messages.Line(caller.lang, clitext.CoordinationSealed, clitext.Params{clitext.ParamNode: expected})), nil
}

func (n Needs) merge(ctx context.Context, input command.Input) (string, error) {
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	lead, err := caller.coordinator.Merge(ctx, gateway.MergeRequest{FromSession: caller.from, Worker: input.Get(paramWorker)})
	if err != nil {
		caller.refuse(clitext.MergeRefused, err)
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.MergeRefused, nil)
	}
	return caller.tell(n.Messages.Line(caller.lang, clitext.CoordinationMerged, clitext.Params{clitext.ParamLead: lead})), nil
}

func (n Needs) done(ctx context.Context, input command.Input) (string, error) {
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	summary := input.Get(paramSummary)
	lead, err := caller.coordinator.Report(ctx, gateway.ReportRequest{FromSession: caller.from, Summary: summary})
	if err != nil {
		refusal := caller.refuse(clitext.ReportRefused, err)
		caller.record(contracts.CoordinationEvent{Kind: "report_failed", SourceSession: caller.from, Summary: refusal})
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.ReportRefused, nil)
	}
	delivered := caller.tell(n.Messages.Line(caller.lang, clitext.CoordinationReportDelivered, clitext.Params{clitext.ParamParent: lead}))
	caller.record(contracts.CoordinationEvent{Kind: "reported", SourceSession: caller.from, ParentSession: lead, Summary: summary})
	return delivered, nil
}

func (n Needs) relay(ctx context.Context, input command.Input) (string, error) {
	caller, err := n.caller(ctx)
	if err != nil {
		return "", err
	}
	agent := input.Get(paramAgent)
	session, err := caller.coordinator.Handoff(ctx, gateway.HandoffRequest{FromSession: caller.from, ToAgent: agent, Task: input.Get(paramTask)})
	if err != nil {
		caller.refuse(clitext.CoordinationHandoffRefused, err)
		return "", n.Messages.CausedFailure(i18n.English, err, clitext.CoordinationHandoffRefused, nil)
	}
	return caller.routed(agent, session), nil
}
