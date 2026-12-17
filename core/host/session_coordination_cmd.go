package host

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	paramTask    = "task"
	paramRole    = "role"
	paramWorker  = "worker"
	paramExpect  = "expected"
)

var coordinationVerbs = map[string]bool{
	verbDelegate: true,
	verbFanout:   true,
	verbRoute:    true,
	verbSeal:     true,
	verbMerge:    true,
	verbDone:     true,
	verbRelay:    true,
}

var (
	errCoordinationNoCaller      = localized.NewSentinel(clitext.HostFaultCoordinationNoCaller, "this command runs from an agent session: the session that calls it is the lead or the worker it speaks for")
	errCoordinationUnavailable   = localized.NewSentinel(clitext.HostFaultCoordinationUnavailable, "session coordination is not available on this host")
	errCoordinationExpectNumber  = localized.NewSentinel(clitext.HostFaultCoordinationExpect, "--expected must be a whole number of workers")
	errCoordinationNoCoordinator = localized.NewSentinel(clitext.HostFaultCoordinationNoCoordinator, "no coordinator is wired on this host")
)

func isSessionCoordinationCommand(args []string) bool {
	return len(args) >= 2 && args[0] == nsSession && coordinationVerbs[args[1]]
}

type coordinationVerbDeps struct {
	messages    *hostMessages
	cliMessages *clitext.Messages
	seedCoord   *coordinatorSlot
}

func (d coordinationVerbDeps) coordinator() (contracts.Coordinator, error) {
	if d.seedCoord == nil || d.seedCoord.coord == nil {
		return nil, errCoordinationNoCoordinator
	}
	return d.seedCoord.coord, nil
}

func (d coordinationVerbDeps) text(key messageKey, params map[string]any) string {
	return d.messages.text(i18n.English, key, params)
}

func (d coordinationVerbDeps) call(ctx context.Context, do func(coord contracts.Coordinator, from string) (string, error)) (string, error) {
	from := principalOf(ctx).Session
	if from == "" {
		return "", errCoordinationNoCaller
	}
	coord, err := d.coordinator()
	if err != nil {
		return "", err
	}
	return do(coord, from)
}

func addSessionCoordinationVerbs(verbs *cli.Declared, messages *hostMessages, cliMessages *clitext.Messages, seedCoord *coordinatorSlot) {
	deps := coordinationVerbDeps{messages: messages, cliMessages: cliMessages, seedCoord: seedCoord}
	verbs.Add(sessionDelegateVerb(deps))
	verbs.Add(sessionFanoutVerb(deps))
	verbs.Add(sessionRouteVerb(deps))
	verbs.Add(sessionSealVerb(deps))
	verbs.Add(sessionMergeVerb(deps))
	verbs.Add(sessionDoneVerb(deps))
	verbs.Add(sessionRelayVerb(deps))
}

func sessionDelegateVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbDelegate).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionDelegate).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				target, err := coord.Delegate(ctx, contracts.DelegateRequest{
					FromSession: from, ToAgent: in.Get(paramAgent), Task: in.Get(paramTask), Role: in.Get(paramRole),
				})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationDelegateRefused, nil)
				}
				return deps.text(msgCoordinationRouted, map[string]any{agentParam: in.Get(paramAgent), "Session": target}), nil
			})
		}))
}

func sessionFanoutVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbFanout).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionFanout).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				spawned, err := coord.FanOut(ctx, contracts.FanOutRequest{
					FromSession: from, ToAgent: in.Get(paramAgent), Tasks: in.Rest, Role: in.Get(paramRole),
				})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationFanoutPartial, map[string]any{countParam: len(spawned)})
				}
				return deps.text(msgCoordinationLaunched, map[string]any{"Count": len(spawned), "Workers": strings.Join(spawned, ", ")}), nil
			})
		}))
}

func sessionRouteVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbRoute).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionRoute).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		ValueParam(paramRole, clitext.CmdParamSessionCoordRole, false).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				agent, session, err := coord.Route(ctx, contracts.RouteRequest{
					FromSession: from, Task: in.Get(paramTask), Role: in.Get(paramRole),
				})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationRouteRefused, nil)
				}
				return deps.text(msgCoordinationRouted, map[string]any{agentParam: agent, "Session": session}), nil
			})
		}))
}

func sessionSealVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbSeal).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionSeal).
		Param(paramExpect, clitext.CmdParamSessionCoordExpected, true).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			expected, err := strconv.Atoi(in.Get(paramExpect))
			if err != nil {
				return "", errCoordinationExpectNumber
			}
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				if _, err := coord.Seal(ctx, contracts.SealRequest{FromSession: from, Expected: expected}); err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationSealRefused, nil)
				}
				return deps.text(msgCoordinationSealed, map[string]any{"Node": expected}), nil
			})
		}))
}

func sessionMergeVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbMerge).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionMerge).
		Param(paramWorker, clitext.CmdParamSessionCoordWorker, true).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				lead, err := coord.Merge(ctx, contracts.MergeRequest{FromSession: from, Worker: in.Get(paramWorker)})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationMergeRefused, nil)
				}
				return deps.text(msgCoordinationMerged, map[string]any{"Lead": lead}), nil
			})
		}))
}

func sessionDoneVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbDone).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionDone).
		Param(paramSummary, clitext.CmdParamSessionCoordSummary, true).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				parent, err := coord.Report(ctx, contracts.ReportRequest{FromSession: from, Summary: in.Get(paramSummary)})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationReportRefused, nil)
				}
				return deps.text(msgCoordinationReportDelivered, map[string]any{"Parent": parent}), nil
			})
		}))
}

func sessionRelayVerb(deps coordinationVerbDeps) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbRelay).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionRelay).
		Param(paramAgent, clitext.CmdParamSessionCoordAgent, true).
		Param(paramTask, clitext.CmdParamSessionCoordTask, true).
		Do(cli.Handler(func(ctx context.Context, in contracts.Input) (string, error) {
			return deps.call(ctx, func(coord contracts.Coordinator, from string) (string, error) {
				session, err := coord.Handoff(ctx, contracts.HandoffRequest{
					FromSession: from, ToAgent: in.Get(paramAgent), Task: in.Get(paramTask),
				})
				if err != nil {
					return "", wrapHost(deps.messages, err, msgCoordinationHandoffRefused, nil)
				}
				return deps.text(msgCoordinationRouted, map[string]any{agentParam: in.Get(paramAgent), "Session": session}), nil
			})
		}))
}
