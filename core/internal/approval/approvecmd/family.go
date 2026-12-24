// Package approvecmd declares the approval commands: it reads their arguments, asks the domain, and renders what it answers.
package approvecmd

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

// FamilyName is the word every approval command starts with.
const FamilyName = "approve"

const (
	verbAllow    = "allow"
	verbAsk      = "ask"
	verbDefaults = "defaults"
	verbDeny     = "deny"
	verbGranted  = "granted"
	verbList     = "list"
	verbMode     = "mode"
	verbQuiet    = "quiet"
	verbRule     = "rule"
	verbRules    = "rules"
)

const (
	paramAlways        = "always"
	paramDayCost       = "day-cost"
	paramFrom          = "from"
	paramID            = "id"
	paramLearned       = "learned-skills"
	paramMode          = "mode"
	paramReason        = "reason"
	paramRemind        = "remind"
	paramRemove        = "rm"
	paramRule          = "rule"
	paramSession       = "session"
	paramSessionCost   = "session-cost"
	paramSubagents     = "subagents"
	paramSubject       = "subject"
	paramSubscriptions = "subscriptions"
	paramTo            = "to"
	paramTool          = "tool"
	paramWait          = "wait"
)

const resource = contracts.Resource(FamilyName)

// Settings keeps the settings of the approvals, and how many were given each day.
type Settings interface {
	ExecutionDefaults() approval.ExecutionDefaults
	ChangeExecutionDefaults(change func(approval.ExecutionDefaults) (approval.ExecutionDefaults, error)) (approval.ExecutionDefaults, error)
	Notifications() approval.Notifications
	ChangeNotifications(change func(approval.Notifications) (approval.Notifications, error)) (approval.Notifications, error)
	ApprovalsOn(day time.Time) int
}

// Questions holds what waits for an answer without being a tool call. Asked reports whether id names one of them, and Pending returns those the caller may see.
type Questions interface {
	Asked(id string) bool
	Answer(ctx context.Context, id string, scope approvaldesk.Scope) error
	Pending(ctx context.Context, now time.Time) []Pending
}

// Sessions is what the commands ask of the sessions. Authenticated reports whether token is the one session holds, and Listed whether the caller may see session. CheckReach refuses a caller that acts on a session it did not delegate. SetMode refuses a mode the backend of session cannot hold. Refreshed gives a session that runs its new mode, and returns what the caller has to know about it.
type Sessions interface {
	Authenticated(session, token string) bool
	Listed(ctx context.Context, session string) bool
	CheckReach(caller, session string) error
	Language(session string) i18n.Language
	SetMode(session, mode string) error
	Refreshed(ctx context.Context, session string) string
}

// Needs is everything the approval commands are built from. Language is the language of the operator, and Answerer is who calls. Ask puts a call of session to the desk and returns the reason of a refusal. RatesRisk reports whether a model rates the calls of the smart mode. LearnedSkills returns the variable that overrides the setting of the same name, and its value. Shown is the subject of a request as people may read it. UnknownSession refuses the name of a session that is not there. Resume wakes the turns that a setting held back. AskBound and ModeBound are the longest those two commands run.
type Needs struct {
	Messages       *clitext.Messages
	Language       func() i18n.Language
	Desk           *approvaldesk.Desk
	Rules          *approval.RuleBook
	Tree           approval.Tree
	Settings       Settings
	Questions      Questions
	Sessions       Sessions
	Answerer       func(ctx context.Context) approval.Answerer
	Ask            func(ctx context.Context, session string, request approval.Request) (approval.Decision, string)
	RatesRisk      func() bool
	LearnedSkills  func() (name, value string)
	Shown          func(request approval.Request) string
	UnknownSession func(session string) error
	Resume         func()
	Now            func() time.Time
	Log            *slog.Logger
	AskBound       time.Duration
	ModeBound      time.Duration
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input contracts.Input) (contracts.Result, error)

// Mount adds the approval commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	node, err := family(needs)
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func family(needs Needs) (contracts.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) contracts.LeafNode {
		return contracts.Leaf(cli.TreeName(verb, &failures), effect, verbs.refusing(run))
	}
	node := contracts.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleOperator,
		readable(leaf(verbList, contracts.EffectRead, verbs.list)).Core(true).AcrossPersons(true),
		readable(leaf(verbGranted, contracts.EffectRead, verbs.granted)),
		personal(leaf(verbAllow, contracts.EffectAdmin, verbs.allow)).HumanDecides(cli.AlwaysHuman).Answers(true).
			ValueParam(paramID, clitext.CmdParamApproveAllowID, false).
			Param(paramSession, clitext.CmdParamApproveAllowSession, false).
			Param(paramAlways, clitext.CmdParamApproveAllowAlways, false),
		personal(leaf(verbDeny, contracts.EffectAdmin, verbs.deny)).Answers(true).
			ValueParam(paramID, clitext.CmdParamApproveAllowID, false).
			ValueParam(paramReason, clitext.CmdParamApproveDenyReason, false),
		personal(leaf(verbDefaults, contracts.EffectAdmin, verbs.defaults)).
			ValueParam(paramWait, clitext.CmdParamApproveDefaultsWait, false).
			ValueParam(paramMode, clitext.CmdParamApproveDefaultsMode, false).
			ValueParam(paramSessionCost, clitext.CmdParamApproveDefaultsCost, false).
			ValueParam(paramDayCost, clitext.CmdParamApproveDefaultsDay, false).
			ValueParam(paramSubagents, clitext.CmdParamApproveDefaultsAgents, false).
			ValueParam(paramSubscriptions, clitext.CmdParamApproveDefaultsSubs, false).
			ValueParam(paramLearned, clitext.CmdParamApproveDefaultsLearned, false),
		personal(leaf(verbQuiet, contracts.EffectAdmin, verbs.quiet)).
			ValueParam(paramFrom, clitext.CmdParamApproveQuietFrom, false).
			ValueParam(paramTo, clitext.CmdParamApproveQuietTo, false).
			ValueParam(paramRemind, clitext.CmdParamApproveQuietRemind, false),
		asked(leaf(verbRule, contracts.EffectAdmin, verbs.rule)).
			ValueParam(paramRule, clitext.CmdParamApproveRuleRule, false).
			ValueParam(paramRemove, clitext.CmdParamApproveRuleRm, false).
			ValueParam(paramSession, clitext.CmdParamApproveRuleSession, false),
		readable(leaf(verbRules, contracts.EffectRead, verbs.rules)).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveRulesSession, false),
		leaf(verbAsk, contracts.EffectSend, verbs.ask).Role(contracts.RoleMember).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			Daemon(contracts.DaemonRequired).Announced(false).Bound(needs.AskBound).Access(resource).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveAskSession, true).
			ValueParam(paramTool, clitext.CmdParamApproveAskTool, true).
			ValueParam(paramSubject, clitext.CmdParamApproveAskSubject, false).CommandLine(),
		asked(leaf(verbMode, contracts.EffectAdmin, verbs.mode)).Bound(needs.ModeBound).SessionParam(paramSession).
			ValueParam(paramSession, clitext.CmdParamApproveModeSession, false).
			ValueParam(paramMode, clitext.CmdParamApproveModeMode, false),
	).Reconciled(false).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func readable(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll)
}

func personal(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(resource)
}

func asked(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).Access(resource).HumanDecides(cli.AlwaysHuman)
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}

func (c commands) said(key clitext.Key, params clitext.Params) (contracts.Result, error) {
	return contracts.DataResult(c.text(key, params)), nil
}

func (c commands) refusing(run runner) runner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		result, err := run(ctx, input)
		if err != nil {
			return contracts.Result{}, c.explain(err)
		}
		return result, nil
	}
}
