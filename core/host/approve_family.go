package host

import (
	"context"
	"errors"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type approveRunner = func(context.Context, contracts.Input) (contracts.Result, error)

const approveResource = contracts.Resource(nsApprove)

func mountApproveFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, hook hookWriter) error {
	node, err := approveFamilyNode(messages, lang, warn, hostState, agents, approvals, sessions, access, hook, reg.Index())
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func approveFamilyNode(messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, hook hookWriter, tree approval.Tree) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	desk := newApprovalDesk(messages, lang, warn, hostState, agents, approvals, sessions)
	node := contracts.Family(
		name(nsApprove), contracts.RoleOperator,
		contracts.Leaf(name("list"), contracts.EffectRead, approveListRun(hostState, approvals, sessions, access, tree)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).Core(true).AcrossPersons(true),
		contracts.Leaf(name("granted"), contracts.EffectRead, approveGrantedRun(hostState)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll),
		contracts.Leaf(name(verbAllow), contracts.EffectAdmin, approveAllowRun(messages, lang, approvals, access)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).HumanDecides(cli.AlwaysHuman).Answers(true).
			ValueParam("id", clitext.CmdParamApproveAllowID, false).
			Param(paramSession, clitext.CmdParamApproveAllowSession, false).
			Param("always", clitext.CmdParamApproveAllowAlways, false),
		contracts.Leaf(name(verbDeny), contracts.EffectAdmin, approveDenyRun(messages, lang, approvals, access)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).Answers(true).
			ValueParam("id", clitext.CmdParamApproveAllowID, false).
			ValueParam(paramReason, clitext.CmdParamApproveDenyReason, false),
		contracts.Leaf(name("defaults"), contracts.EffectAdmin, approveDefaultsRun(messages, lang, hostState, sessions)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).
			ValueParam("wait", clitext.CmdParamApproveDefaultsWait, false).
			ValueParam("mode", clitext.CmdParamApproveDefaultsMode, false).
			ValueParam("session-cost", clitext.CmdParamApproveDefaultsCost, false).
			ValueParam("day-cost", clitext.CmdParamApproveDefaultsDay, false).
			ValueParam("subagents", clitext.CmdParamApproveDefaultsAgents, false).
			ValueParam("subscriptions", clitext.CmdParamApproveDefaultsSubs, false).
			ValueParam("learned-skills", clitext.CmdParamApproveDefaultsLearned, false),
		contracts.Leaf(name(verbQuiet), contracts.EffectAdmin, approveQuietRun(messages, lang, hostState)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).
			ValueParam(flagFrom, clitext.CmdParamApproveQuietFrom, false).
			ValueParam(flagTo, clitext.CmdParamApproveQuietTo, false).
			ValueParam(flagRemind, clitext.CmdParamApproveQuietRemind, false),
		contracts.Leaf(name("rule"), contracts.EffectAdmin, approveRuleRun(messages, lang, hostState)).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).Access(approveResource).HumanDecides(cli.AlwaysHuman).
			ValueParam("rule", clitext.CmdParamApproveRuleRule, false).
			ValueParam("rm", clitext.CmdParamApproveRuleRm, false).
			ValueParam(paramSession, clitext.CmdParamApproveRuleSession, false),
		contracts.Leaf(name("rules"), contracts.EffectRead, approveRulesRun(messages, lang, ruleBookOf(hostState))).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveRulesSession, false),
		contracts.Leaf(name("ask"), contracts.EffectSend, approveAskRun(desk)).Role(contracts.RoleMember).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).Daemon(contracts.DaemonRequired).Announced(false).Bound(hookDeskBound()).Access(approveResource).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveAskSession, true).
			ValueParam("tool", clitext.CmdParamApproveAskTool, true).
			ValueParam("subject", clitext.CmdParamApproveAskSubject, false).CommandLine(),
		contracts.Leaf(name("mode"), contracts.EffectAdmin, approveModeRun(messages, hostState, lang, hook)).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).Access(approveResource).HumanDecides(cli.AlwaysHuman).Bound(manager.MCPOperationTimeout+manager.MCPRefreshMargin).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveModeSession, false).
			ValueParam("mode", clitext.CmdParamApproveModeMode, false),
	).Reconciled(false).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
