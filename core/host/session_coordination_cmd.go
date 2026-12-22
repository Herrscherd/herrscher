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

func isCoordinationVerb(verb string) bool {
	switch verb {
	case verbDelegate, verbFanout, verbRoute, verbSeal, verbMerge, verbDone, verbRelay:
		return true
	}
	return false
}

var (
	errCoordinationNoCaller      = localized.NewSentinel(clitext.HostFaultCoordinationNoCaller, "this command runs from an agent session: the session that calls it is the lead or the worker it speaks for")
	errCoordinationExpectNumber  = localized.NewSentinel(clitext.HostFaultCoordinationExpect, "--expected must be a whole number of workers")
	errCoordinationNoCoordinator = localized.NewSentinel(clitext.HostFaultCoordinationNoCoordinator, "no coordinator is wired on this host")
	errCoordinationNoPosture     = localized.NewSentinel(clitext.HostFaultCoordinationNoPosture, "this host cannot set the approval mode of a worker, so --approvals is refused")
)

func isSessionCoordinationCommand(args []string) bool {
	return len(args) >= 2 && args[0] == nsSession && isCoordinationVerb(args[1])
}

type coordinationVerbDeps struct {
	messages    *hostMessages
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

func (d coordinationVerbDeps) text(from string, key messageKey, params map[string]any) string {
	return d.messages.text(d.callerLanguage(from), key, params)
}

func (d coordinationVerbDeps) report(from, text string) string {
	d.publish(from, statusEvent(text))
	return text
}

func (d coordinationVerbDeps) warnRefusal(from string, lang i18n.Language, key messageKey, params map[string]any, err error) {
	warnCoordinationRefusal(d.messages, d.cliMessages, d.warnings, lang, from, d.messages.text(lang, key, params), err)
}

func warnCoordinationRefusal(messages *hostMessages, cliMessages *clitext.Messages, w io.Writer, lang i18n.Language, name, refusal string, err error) {
	warnTo(messages, w, lang, msgWarnCoordinationRefused, map[string]any{
		nameParam:   name,
		"Refusal":   refusal,
		detailParam: localizeHostError(messages, cliMessages, lang, err),
	})
}

func (d coordinationVerbDeps) refused(from string, key messageKey, err error) string {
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

func coordinationRefusal(messages *hostMessages, lang i18n.Language, key messageKey, params map[string]any, err error) string {
	if orphan, found := errors.AsType[*orphanedSessionError](err); found {
		return messages.text(lang, msgCoordinationOrphanNotice, map[string]any{nameParam: orphan.Session})
	}
	if orphan, found := errors.AsType[*orphanReportError](err); found {
		return messages.text(lang, msgCoordinationOrphanReportRefused, map[string]any{nameParam: orphan.Session})
	}
	return messages.text(lang, key, params)
}

func coordinationPartialFanOut(messages *hostMessages, lang i18n.Language, launched int, status string, err error) string {
	if _, found := errors.AsType[*orphanedSessionError](err); !found {
		return status
	}
	return messages.text(lang, msgCoordinationFanoutPartialOrphan, map[string]any{countParam: launched, "Notice": status})
}

func (d coordinationVerbDeps) call(ctx context.Context, handle func(coord contracts.Coordinator, from string) (string, error)) (string, error) {
	from := principalOf(ctx).Session
	if from == "" {
		return "", errCoordinationNoCaller
	}
	coord, err := d.coordinator()
	if err != nil {
		return "", err
	}
	return handle(coord, from)
}

func addSessionCoordinationVerbs(verbs *cli.Declared, messages *hostMessages, cliMessages *clitext.Messages, sessions sessionFinder, operator languageSource, notices *sessionNotices, warnings io.Writer, seedCoord *coordinatorSlot, mergeMu *ctxMutex) {
	deps := coordinationVerbDeps{messages: messages, cliMessages: cliMessages, sessions: sessions, operator: operator, notices: notices, warnings: warnings, seedCoord: seedCoord, mergeMu: mergeMu}
	verbs.Add(sessionDelegateVerb(deps))
	verbs.Add(sessionFanoutVerb(deps))
	verbs.Add(sessionRouteVerb(deps))
	verbs.Add(sessionSealVerb(deps))
	verbs.Add(sessionMergeVerb(deps))
	verbs.Add(sessionDoneVerb(deps))
	verbs.Add(sessionRelayVerb(deps))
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

func sessionDelegateVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbDelegate).Bound(sessionSpawnLimit).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionDelegate).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		ValueParam(paramApprovals, clitext.CmdParamSessionCreateApprovals, false).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, sessionSpawnLimit)
			defer cancel()
			approvals := strings.TrimSpace(input.Get(paramApprovals))
			if _, ok := approval.ParseMode(approvals); approvals != "" && !ok {
				return "", &manager.UnknownApprovalModeError{Mode: approvals}
			}
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				agent := input.Get(paramAgent)
				target, err := delegateWithPosture(ctx, coord, contracts.DelegateRequest{
					FromSession: from, ToAgent: agent, Task: input.Get(paramTask), Role: input.Get(paramRole),
				}, approvals)
				if err != nil {
					refusal := deps.refused(from, msgCoordinationDelegateRefused, err)
					deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
						Kind: "delegate_failed", SourceSession: from, Agent: agent, Summary: refusal,
					}))
					return "", wrapHost(deps.messages, err, msgCoordinationDelegateRefused, nil)
				}
				deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
					Kind: "delegated", SourceSession: from, TargetSession: target, Agent: agent,
				}))
				return deps.text(from, msgCoordinationRouted, map[string]any{agentParam: agent, sessionParam: target}), nil
			})
		}))
}

func sessionFanoutVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbFanout).Bound(sessionSpawnLimit).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionFanout).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, sessionSpawnLimit)
			defer cancel()
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				spawned, err := coord.FanOut(ctx, contracts.FanOutRequest{
					FromSession: from, ToAgent: input.Get(paramAgent), Tasks: input.Rest, Role: input.Get(paramRole),
				})
				if err != nil {
					lang := deps.callerLanguage(from)
					deps.warnRefusal(from, lang, msgCoordinationFanoutPartial, map[string]any{countParam: len(spawned)}, err)
					status := coordinationRefusal(deps.messages, lang, msgCoordinationFanoutPartial, map[string]any{countParam: len(spawned)}, err)
					deps.publish(from, statusEvent(coordinationPartialFanOut(deps.messages, lang, len(spawned), status, err)))
					return "", wrapHost(deps.messages, err, msgCoordinationFanoutPartial, map[string]any{countParam: len(spawned)})
				}
				return deps.report(from, deps.text(from, msgCoordinationLaunched, map[string]any{"Count": len(spawned), "Workers": strings.Join(spawned, ", ")})), nil
			})
		}))
}

func sessionRouteVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbRoute).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionRoute).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				agent, session, err := coord.Route(ctx, contracts.RouteRequest{
					FromSession: from, Task: input.Get(paramTask), Role: input.Get(paramRole),
				})
				if err != nil {
					deps.refused(from, msgCoordinationRouteRefused, err)
					return "", wrapHost(deps.messages, err, msgCoordinationRouteRefused, nil)
				}
				return deps.report(from, deps.text(from, msgCoordinationRouted, map[string]any{agentParam: agent, sessionParam: session})), nil
			})
		}))
}

func sessionSealVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbSeal).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionSeal).
		Param(paramExpect, clitext.CmdParamSessionCoordExpected, true).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			expected, err := strconv.Atoi(input.Get(paramExpect))
			if err != nil {
				return "", errCoordinationExpectNumber
			}
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				if _, err := coord.Seal(ctx, contracts.SealRequest{FromSession: from, Expected: expected}); err != nil {
					deps.refused(from, msgCoordinationSealRefused, err)
					return "", wrapHost(deps.messages, err, msgCoordinationSealRefused, nil)
				}
				return deps.report(from, deps.text(from, msgCoordinationSealed, map[string]any{"Node": expected})), nil
			})
		}))
}

func sessionMergeVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbMerge).Bound(sessionMergeLimit).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionMerge).
		Param(paramWorker, clitext.CmdParamSessionCoordWorker, true).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, sessionMergeLimit)
			defer cancel()
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				if err := deps.mergeMu.LockContext(ctx); err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationMergeRefused, nil)
				}
				lead, err := coord.Merge(ctx, contracts.MergeRequest{FromSession: from, Worker: input.Get(paramWorker)})
				deps.mergeMu.Unlock()
				if err != nil {
					deps.refused(from, msgCoordinationMergeRefused, err)
					return "", wrapHost(deps.messages, err, msgCoordinationMergeRefused, nil)
				}
				return deps.report(from, deps.text(from, msgCoordinationMerged, map[string]any{"Lead": lead})), nil
			})
		}))
}

func sessionDoneVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbDone).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionDone).
		Param(paramSummary, clitext.CmdParamSessionCoordSummary, true).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				summary := input.Get(paramSummary)
				parent, err := coord.Report(ctx, contracts.ReportRequest{FromSession: from, Summary: summary})
				if err != nil {
					refusal := deps.refused(from, msgCoordinationReportRefused, err)
					deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
						Kind: "report_failed", SourceSession: from, Summary: refusal,
					}))
					return "", wrapHost(deps.messages, err, msgCoordinationReportRefused, nil)
				}
				delivered := deps.report(from, deps.text(from, msgCoordinationReportDelivered, map[string]any{"Parent": parent}))
				deps.publish(from, coordinationEvent(contracts.CoordinationEvent{
					Kind: "reported", SourceSession: from, ParentSession: parent, Summary: summary,
				}))
				return delivered, nil
			})
		}))
}

func sessionRelayVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbRelay).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionRelay).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		Do(cli.Handler(func(ctx context.Context, input contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				agent := input.Get(paramAgent)
				session, err := coord.Handoff(ctx, contracts.HandoffRequest{
					FromSession: from, ToAgent: agent, Task: input.Get(paramTask),
				})
				if err != nil {
					deps.refused(from, msgCoordinationHandoffRefused, err)
					return "", wrapHost(deps.messages, err, msgCoordinationHandoffRefused, nil)
				}
				return deps.text(from, msgCoordinationRouted, map[string]any{agentParam: agent, sessionParam: session}), nil
			})
		}))
}
