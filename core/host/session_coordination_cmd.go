package host

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbDelegate   = "delegate"
	verbFanout     = "fanout"
	verbRoute      = "route"
	verbSeal       = "seal"
	verbMerge      = "merge"
	verbDone       = "done"
	verbRelay      = "relay"
	paramTask      = "task"
	paramRole      = "role"
	paramWorker    = "worker"
	paramExpect    = "expected"
	paramApprovals = "approvals"
)

var (
	errCoordinationNoCaller      = localized.NewSentinel(clitext.HostFaultCoordinationNoCaller, "this command runs from an agent session: the session that calls it is the lead or the worker it speaks for")
	errCoordinationExpectNumber  = localized.NewSentinel(clitext.HostFaultCoordinationExpect, "--expected must be a whole number of workers")
	errCoordinationNoCoordinator = localized.NewSentinel(clitext.HostFaultCoordinationNoCoordinator, "no coordinator is wired on this host")
	errCoordinationNoPosture     = localized.NewSentinel(clitext.HostFaultCoordinationNoPosture, "this host cannot set the approval mode of a worker, so --approvals is refused")
)

type coordinationVerbDeps struct {
	messages    *clitext.Messages
	sessions    sessionFinder
	operator    languageSource
	notices     *sessionNotices
	seedCoord   *coordinatorSlot
	mergeMu     *ctxMutex
	cliMessages *clitext.Messages
	warnings    io.Writer
}

func (d coordinationVerbDeps) coordinator() (contracts.Coordinator, error) {
	if d.seedCoord == nil || d.seedCoord.coord == nil {
		return nil, errCoordinationNoCoordinator
	}
	return d.seedCoord.coord, nil
}

func (d coordinationVerbDeps) callerLanguage(from string) i18n.Language {
	if d.sessions == nil {
		return i18n.Resolve(d.operator())
	}
	return namedSessionLanguage(d.sessions, from, d.operator())
}

func (d coordinationVerbDeps) text(from string, key clitext.Key, params map[string]any) string {
	return d.messages.For(d.callerLanguage(from)).Text(key, params)
}

func (d coordinationVerbDeps) report(from, text string) string {
	d.publish(from, statusEvent(text))
	return text
}

func (d coordinationVerbDeps) warnRefusal(from string, lang i18n.Language, key clitext.Key, params map[string]any, err error) {
	warnCoordinationRefusal(d.messages, d.cliMessages, d.warnings, lang, from, d.messages.For(lang).Text(key, params), err)
}

func warnCoordinationRefusal(messages *clitext.Messages, cliMessages *clitext.Messages, w io.Writer, lang i18n.Language, name, refusal string, err error) {
	warnToCaused(messages, w, lang, localizeHostError(messages, cliMessages, lang, err), clitext.WarnCoordinationRefused, map[string]any{
		clitext.ParamName: name,
		"Refusal":         refusal,
	})
}

func (d coordinationVerbDeps) refused(from string, key clitext.Key, err error) string {
	lang := d.callerLanguage(from)
	d.warnRefusal(from, lang, key, nil, err)
	refusal := coordinationRefusal(d.messages, lang, key, nil, err)
	d.publish(from, statusEvent(refusal))
	return refusal
}

func (d coordinationVerbDeps) publish(from string, events ...contracts.Event) {
	for i := range events {
		d.notices.emit(from, events[i])
	}
}

func statusEvent(text string) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Text: text}
}

func coordinationEvent(outcome contracts.CoordinationEvent) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Coordination: &outcome}
}

func coordinationRefusal(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params map[string]any, err error) string {
	if orphan, found := errors.AsType[*orphanedSessionError](err); found {
		return messages.For(lang).Text(clitext.CoordinationOrphanNotice, map[string]any{clitext.ParamName: orphan.Session})
	}
	if orphan, found := errors.AsType[*orphanReportError](err); found {
		return messages.For(lang).Text(clitext.CoordinationOrphanReportRefused, map[string]any{clitext.ParamName: orphan.Session})
	}
	return messages.For(lang).Text(key, params)
}

func coordinationPartialFanOut(messages *clitext.Messages, lang i18n.Language, launched int, status string, err error) string {
	if _, found := errors.AsType[*orphanedSessionError](err); !found {
		return status
	}
	return messages.For(lang).Text(clitext.CoordinationFanoutPartialOrphan, map[string]any{clitext.ParamCount: launched, "Notice": status})
}

func (d coordinationVerbDeps) call(ctx context.Context, handle func(coord contracts.Coordinator, from string) (string, error)) (string, error) {
	from := authz.PrincipalFrom(ctx).Session
	if from == "" {
		return "", errCoordinationNoCaller
	}
	coord, err := d.coordinator()
	if err != nil {
		return "", err
	}
	return handle(coord, from)
}

func sessionCoordinationLeaves(name func(string) contracts.Name, messages *clitext.Messages, cliMessages *clitext.Messages, sessions sessionFinder, operator languageSource, notices *sessionNotices, warnings io.Writer, seedCoord *coordinatorSlot, mergeMu *ctxMutex) []contracts.Command {
	deps := coordinationVerbDeps{messages: messages, cliMessages: cliMessages, sessions: sessions, operator: operator, notices: notices, warnings: warnings, seedCoord: seedCoord, mergeMu: mergeMu}
	return []contracts.Command{
		sessionDelegateLeaf(name, deps),
		sessionFanoutLeaf(name, deps),
		sessionRouteLeaf(name, deps),
		sessionSealLeaf(name, deps),
		sessionMergeLeaf(name, deps),
		sessionDoneLeaf(name, deps),
		sessionRelayLeaf(name, deps),
	}
}

type postureDelegator interface {
	DelegateWithPosture(ctx context.Context, req contracts.DelegateRequest, approvals string) (string, error)
}

func delegateWithPosture(ctx context.Context, coord contracts.Coordinator, req contracts.DelegateRequest, approvals string) (string, error) {
	if approvals == "" {
		return coord.Delegate(ctx, req)
	}
	posted, ok := coord.(postureDelegator)
	if !ok {
		return "", errCoordinationNoPosture
	}
	return posted.DelegateWithPosture(ctx, req, approvals)
}

func sessionDelegateLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbDelegate), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, sessionSpawnLimit)
		defer cancel()
		approvals := strings.TrimSpace(input.Get(paramApprovals))
		if _, ok := approval.ParseMode(approvals); approvals != "" && !ok {
			return contracts.Result{}, &manager.UnknownApprovalModeError{Mode: approvals}
		}
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			agent := input.Get(paramAgent)
			target, err := delegateWithPosture(ctx, coord, contracts.DelegateRequest{
				FromSession: from, ToAgent: agent, Task: input.Get(paramTask), Role: input.Get(paramRole),
			}, approvals)
			if err != nil {
				refusal := deps.refused(from, clitext.CoordinationDelegateRefused, err)
				deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
					Kind: "delegate_failed", SourceSession: from, Agent: agent, Summary: refusal,
				}))
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationDelegateRefused, nil)
			}
			deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
				Kind: "delegated", SourceSession: from, TargetSession: target, Agent: agent,
			}))
			return deps.text(from, clitext.CoordinationRouted, map[string]any{clitext.ParamAgent: agent, clitext.ParamSession: target}), nil
		}))
	}).Bound(sessionSpawnLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		ValueParam(paramApprovals, clitext.CmdParamSessionCreateApprovals, false)
}

func sessionFanoutLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbFanout), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, sessionSpawnLimit)
		defer cancel()
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			spawned, err := coord.FanOut(ctx, contracts.FanOutRequest{
				FromSession: from, ToAgent: input.Get(paramAgent), Tasks: input.Rest, Role: input.Get(paramRole),
			})
			if err != nil {
				lang := deps.callerLanguage(from)
				deps.warnRefusal(from, lang, clitext.CoordinationFanoutPartial, map[string]any{clitext.ParamCount: len(spawned)}, err)
				status := coordinationRefusal(deps.messages, lang, clitext.CoordinationFanoutPartial, map[string]any{clitext.ParamCount: len(spawned)}, err)
				deps.publish(from, statusEvent(coordinationPartialFanOut(deps.messages, lang, len(spawned), status, err)))
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationFanoutPartial, map[string]any{clitext.ParamCount: len(spawned)})
			}
			return deps.report(from, deps.text(from, clitext.CoordinationLaunched, map[string]any{"Count": len(spawned), "Workers": strings.Join(spawned, ", ")})), nil
		}))
	}).Bound(sessionSpawnLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false)
}

func sessionRouteLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbRoute), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			agent, session, err := coord.Route(ctx, contracts.RouteRequest{
				FromSession: from, Task: input.Get(paramTask), Role: input.Get(paramRole),
			})
			if err != nil {
				deps.refused(from, clitext.CoordinationRouteRefused, err)
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationRouteRefused, nil)
			}
			return deps.report(from, deps.text(from, clitext.CoordinationRouted, map[string]any{clitext.ParamAgent: agent, clitext.ParamSession: session})), nil
		}))
	}).Bound(sessionSpawnLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false)
}

func sessionSealLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbSeal), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		expected, err := strconv.Atoi(input.Get(paramExpect))
		if err != nil {
			return contracts.Result{}, errCoordinationExpectNumber
		}
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			if _, err := coord.Seal(ctx, contracts.SealRequest{FromSession: from, Expected: expected}); err != nil {
				deps.refused(from, clitext.CoordinationSealRefused, err)
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationSealRefused, nil)
			}
			return deps.report(from, deps.text(from, clitext.CoordinationSealed, map[string]any{"Node": expected})), nil
		}))
	}).Bound(sessionMergeLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramExpect, clitext.CmdParamSessionCoordExpected, true)
}

func sessionMergeLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbMerge), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, sessionMergeLimit)
		defer cancel()
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			if err := deps.mergeMu.LockContext(ctx); err != nil {
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationMergeRefused, nil)
			}
			lead, err := coord.Merge(ctx, contracts.MergeRequest{FromSession: from, Worker: input.Get(paramWorker)})
			deps.mergeMu.Unlock()
			if err != nil {
				deps.refused(from, clitext.CoordinationMergeRefused, err)
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationMergeRefused, nil)
			}
			return deps.report(from, deps.text(from, clitext.CoordinationMerged, map[string]any{"Lead": lead})), nil
		}))
	}).Bound(sessionMergeLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramWorker, clitext.CmdParamSessionCoordWorker, true)
}

func sessionDoneLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbDone), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			summary := input.Get(paramSummary)
			parent, err := coord.Report(ctx, contracts.ReportRequest{FromSession: from, Summary: summary})
			if err != nil {
				refusal := deps.refused(from, clitext.CoordinationReportRefused, err)
				deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
					Kind: "report_failed", SourceSession: from, Summary: refusal,
				}))
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationReportRefused, nil)
			}
			delivered := deps.report(from, deps.text(from, clitext.CoordinationReportDelivered, map[string]any{"Parent": parent}))
			deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
				Kind: "reported", SourceSession: from, ParentSession: parent, Summary: summary,
			}))
			return delivered, nil
		}))
	}).Bound(sessionMergeLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramSummary, clitext.CmdParamSessionCoordSummary, true)
}

func sessionRelayLeaf(name func(string) contracts.Name, deps coordinationVerbDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbRelay), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
			agent := input.Get(paramAgent)
			session, err := coord.Handoff(ctx, contracts.HandoffRequest{
				FromSession: from, ToAgent: agent, Task: input.Get(paramTask),
			})
			if err != nil {
				deps.refused(from, clitext.CoordinationHandoffRefused, err)
				return "", deps.messages.CausedFailure(i18n.English, err, clitext.CoordinationHandoffRefused, nil)
			}
			return deps.text(from, clitext.CoordinationRouted, map[string]any{clitext.ParamAgent: agent, clitext.ParamSession: session}), nil
		}))
	}).Bound(sessionSpawnLimit).Reconciled(false).Sessions(contracts.SessionAll).Access(sessionResource).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true)
}
