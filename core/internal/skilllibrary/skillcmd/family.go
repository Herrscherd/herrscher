// Package skillcmd declares the commands of skills: it reads their arguments, asks the library, and renders what it answers.
package skillcmd

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
)

// FamilyName is the word every skill command starts with.
const FamilyName = "skill"

const resource = contracts.Resource(FamilyName)

const (
	verbList        = "list"
	verbProjections = "projections"
	verbShow        = "show"
	verbRead        = "read"
	verbVersions    = "versions"
	verbCreate      = "create"
	verbEdit        = "edit"
	verbRevert      = "revert"
	verbShare       = "share"
	verbImport      = "import"
	verbPromote     = "promote"
	verbPropose     = "propose"
	verbProposals   = "proposals"
	verbProposal    = "proposal"
	verbAccept      = "accept"
	verbRefuse      = "refuse"
	verbActivate    = "activate"
	verbUsage       = "usage"
)

const (
	paramLimit   = "limit"
	paramBody    = "body"
	paramFrom    = "from"
	paramOwner   = "owner"
	paramNote    = "note"
	paramExpect  = "expect"
	paramTo      = "to"
	paramAs      = "as"
	paramReason  = "reason"
	paramFile    = "file"
	paramName    = "name"
	paramAgent   = "agent"
	paramDefault = "default"
	paramWhen    = "when"
	paramOff     = "off"
	paramSession = "session"
	paramKey     = "key"
)

// Settings is what the configuration says of skills. Offered is false when sessions are given none.
type Settings struct {
	Offered bool
	Roots   []string
}

// Sessions reads what the skills say in one session. The bool is false when the session is unknown.
type Sessions interface {
	SessionSkills(session string) (skilllibrary.SessionSkills, bool, error)
	AgentOf(session string) (string, error)
}

// Projects names the projects that own skills.
type Projects interface {
	ProjectID(name string) (string, bool)
	ProjectName(id string) (string, bool)
}

// ProjectFolder is the directory a local project keeps its repositories in, named by the project.
type ProjectFolder struct {
	Project string
	Dir     string
}

// AgentEngine is a compiled agent engine: its provider kind, its display name, and the directory it loads skills from, empty when the host relays them.
type AgentEngine struct {
	Provider  string
	Name      string
	SkillsDir string
}

// Needs is everything the commands are built from. Language is the language of the operator. Acting says who runs a command. Lend opens the memory for one command and closes it after.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Desk     *skilllibrary.Desk
	Acting   func(ctx context.Context) (authz.Actor, error)
	Lend     plugin.MemoryLender
	Settings func() Settings
	Projects Projects
	Repos    *skillrepo.Service
	Sessions Sessions
	Openings OpeningsReader
	Budgets  BudgetReader
	Clock    func() time.Time
	Hostname func() (string, error)
	Folders  func() []ProjectFolder
	Engines  func() []AgentEngine
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input command.Input) (contracts.Result, error)

// Family returns the skill commands built from needs.
func Family(needs Needs) (command.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	reads := func(verb string, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), contracts.EffectRead, run).Sessions(command.SessionReads)
	}
	changes := func(verb string, effect contracts.Effect, role contracts.Role, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, run).
			Role(role).Access(resource).Sessions(command.SessionNever).Stewards(command.SessionNever)
	}
	writes := func(verb string, run runner) command.LeafNode {
		return changes(verb, contracts.EffectWrite, contracts.RoleMember, run)
	}
	node := command.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleViewer,
		reads(verbList, verbs.list).Daemon(command.DaemonIfRunning).Reconciled(false).Core(true).Reach(contracts.UIReachAll()).
			Param(paramLimit, clitext.CmdParamSkillListLimit, false).
			ValueParam(paramSession, clitext.CmdParamSkillSession, false),
		reads(verbProjections, verbs.projections),
		reads(verbShow, verbs.show).Access(resource).
			ValueParam(paramSession, clitext.CmdParamSkillSession, false),
		reads(verbVersions, verbs.versions).Access(resource),
		reads(verbRead, verbs.read).Access(resource).
			ValueParam(paramKey, clitext.CmdParamSkillReadKey, true),
		writes(verbCreate, verbs.create).
			ValueParam(paramOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false).
			ValueParam(paramBody, clitext.CmdParamSkillBody, false).
			ValueParam(paramFrom, clitext.CmdParamSkillFrom, false),
		writes(verbEdit, verbs.edit).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false).
			ValueParam(paramBody, clitext.CmdParamSkillBody, false).
			ValueParam(paramFrom, clitext.CmdParamSkillFrom, false).
			ValueParam(paramExpect, clitext.CmdParamSkillExpect, false),
		writes(verbRevert, verbs.revert).
			ValueParam(paramTo, clitext.CmdParamSkillTo, true).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false),
		writes(verbShare, verbs.share).
			ValueParam(paramOwner, clitext.CmdParamSkillOwner, true),
		changes(verbImport, contracts.EffectWrite, contracts.RoleOwner, verbs.importSkill).
			ValueParam(paramOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false).
			ValueParam(paramFrom, clitext.CmdParamSkillFrom, false),
		writes(verbPromote, verbs.promote).Daemon(command.DaemonIfRunning).Reconciled(false).
			ValueParam(paramOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false).
			ValueParam(paramAs, clitext.CmdParamSkillAs, false),
		command.Leaf(cli.TreeName(verbPropose, &failures), contracts.EffectWrite, verbs.propose).
			Access(resource).Sessions(command.SessionAll).Stewards(command.SessionAll).
			ValueParam(paramNote, clitext.CmdParamSkillNote, false).
			ValueParam(paramBody, clitext.CmdParamSkillBody, false).
			ValueParam(paramFrom, clitext.CmdParamSkillFrom, false),
		reads(verbProposals, verbs.proposals).Access(resource),
		reads(verbProposal, verbs.proposal).Access(resource).
			ValueParam(paramFile, clitext.CmdParamSkillFile, false),
		writes(verbAccept, verbs.accept).
			ValueParam(paramExpect, clitext.CmdParamSkillExpect, false),
		writes(verbRefuse, verbs.refuse).
			ValueParam(paramReason, clitext.CmdParamSkillReason, false),
		changes(verbActivate, contracts.EffectAdmin, contracts.RoleOwner, verbs.activate).
			HumanDecides(cli.AlwaysHuman).
			ValueParam(paramName, clitext.CmdParamSkillName, false).
			ValueParam(paramAgent, clitext.CmdParamSkillAgent, false).
			Param(paramDefault, clitext.CmdParamSkillDefault, false).
			ValueParam(paramWhen, clitext.CmdParamSkillWhen, false).
			Param(paramOff, clitext.CmdParamSkillOff, false),
		reads(verbUsage, verbs.usage).Access(resource).
			ValueParam(paramDays, clitext.CmdParamSkillUsageDays, false),
		repoGroup(verbs, &failures),
	).Plugins(true)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
