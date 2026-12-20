package host

import (
	"errors"
	"io"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const approveResource = contracts.Resource(nsApprove)

type approveFamily struct {
	cliMessages *clitext.Messages
	lang        languageSource
	warn        io.Writer
	store       *state.State
	approvals   *approvalTable
	sessions    *sessionTable
	desk        *approvalDesk
	hook        hookWriter
}

func mountApproveFamily(reg *cli.Registry, family approveFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func (f approveFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsApprove), contracts.RoleOperator,
		contracts.Leaf(name("list"), contracts.EffectRead, approveListRun(f.cliMessages, f.lang, f.store, f.approvals, f.sessions)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("granted"), contracts.EffectRead, approveGrantedRun(f.store)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("rules"), contracts.EffectRead, approveRulesRun(f.cliMessages, f.lang, f.store)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			ValueParam(paramSession, clitext.CmdParamApproveRulesSession, false).SessionParam(paramSession),
		contracts.Leaf(name(verbAllow), contracts.EffectAdmin, approveAllowRun(f.cliMessages, f.lang, f.approvals, f.store, f.sessions)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).HumanDecides(alwaysHuman).Answers(true).Reconciled(false).
			ValueParam("id", clitext.CmdParamApproveAllowID, false).
			Param(paramSession, clitext.CmdParamApproveAllowSession, false).
			Param("always", clitext.CmdParamApproveAllowAlways, false),
		contracts.Leaf(name(verbDeny), contracts.EffectAdmin, approveDenyRun(f.cliMessages, f.lang, f.approvals, f.store, f.sessions)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).Answers(true).Reconciled(false).
			ValueParam("id", clitext.CmdParamApproveAllowID, false).
			ValueParam(paramReason, clitext.CmdParamApproveDenyReason, false),
		contracts.Leaf(name("rule"), contracts.EffectAdmin, approveRuleRun(f.cliMessages, f.lang, f.store)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).HumanDecides(alwaysHuman).
			ValueParam("rule", clitext.CmdParamApproveRuleRule, false).
			ValueParam("rm", clitext.CmdParamApproveRuleRm, false).
			ValueParam(paramSession, clitext.CmdParamApproveRuleSession, false),
		contracts.Leaf(name("mode"), contracts.EffectAdmin, approveModeRun(f.cliMessages, f.store, f.lang, f.hook)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).HumanDecides(alwaysHuman).
			ValueParam(paramSession, clitext.CmdParamApproveModeSession, false).SessionParam(paramSession).
			ValueParam("mode", clitext.CmdParamApproveModeMode, false),
		contracts.Leaf(name("defaults"), contracts.EffectAdmin, approveDefaultsRun(f.cliMessages, f.lang, f.store)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).
			ValueParam("wait", clitext.CmdParamApproveDefaultsWait, false).
			ValueParam("mode", clitext.CmdParamApproveDefaultsMode, false).
			ValueParam("session-cost", clitext.CmdParamApproveDefaultsCost, false).
			ValueParam("day-cost", clitext.CmdParamApproveDefaultsDay, false).
			ValueParam("subagents", clitext.CmdParamApproveDefaultsAgents, false).
			ValueParam("subscriptions", clitext.CmdParamApproveDefaultsSubs, false),
		contracts.Leaf(name(verbQuiet), contracts.EffectAdmin, approveQuietRun(f.cliMessages, f.lang, f.store)).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(approveResource).
			ValueParam(flagFrom, clitext.CmdParamApproveQuietFrom, false).
			ValueParam(flagTo, clitext.CmdParamApproveQuietTo, false).
			ValueParam(flagRemind, clitext.CmdParamApproveQuietRemind, false),
		contracts.Leaf(name("ask"), contracts.EffectSend, approveAskRun(f.desk)).Role(contracts.RoleMember).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).Access(approveResource).Bound(approveAskBound()).Daemon(contracts.DaemonRequired).Announced(false).Reconciled(false).
			ValueParam(paramSession, clitext.CmdParamApproveAskSession, true).SessionParam(paramSession).
			ValueParam("tool", clitext.CmdParamApproveAskTool, true).
			ValueParam("subject", clitext.CmdParamApproveAskSubject, false).CommandLine(),
	)
	node = node.Daemon(contracts.DaemonIfRunning).Reconciled(true)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func approveAskBound() time.Duration {
	return HookAnswerWait()
}
