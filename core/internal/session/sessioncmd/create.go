package sessioncmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/language"
)

const (
	paramChannel       = "channel-id"
	paramUnder         = "under"
	paramTerminalOnly  = "terminal-only"
	paramClone         = "clone"
	paramBranch        = "branch"
	paramWorktree      = "worktree"
	paramShared        = "shared"
	paramBackend       = "backend"
	paramGateways      = "gateways"
	paramAgent         = "agent"
	paramNoAgent       = "no-agent"
	paramAccount       = "account"
	paramConnection    = "connection"
	paramHost          = "host"
	paramApprovals     = "approvals"
	paramMemoryProject = "memory-project"
	paramMemoryAgent   = "memory-agent"
	paramProjectPinned = "project-pinned"
	paramExtractor     = "extractor"
	paramJournal       = "journal"
	paramConsolidate   = "consolidate-every"
	paramLanguage      = "lang"
	paramParent        = "parent"
)

func createLeaf(name command.Name, needs LifecycleNeeds) command.LeafNode {
	return command.Leaf(name, contracts.EffectWrite, needs.create).
		Bound(lifecycle.RoomWait+workplace.CloneTimeout+lifecycle.StopGrace).
		Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAsks).
		Access(authz.SessionResource).SessionRefusal(clitext.HostFaultRefusalSessionCreate).
		HumanDecides(func(args []string) bool { return cli.HasFlag(args, "--"+paramApprovals) }).
		Param(paramName, clitext.CmdParamSessionCreateName, true).
		Param(paramChannel, clitext.CmdParamSessionCreateChannelID, false).
		Param(paramUnder, clitext.CmdParamSessionCreateUnder, false).
		Param(paramProject, clitext.CmdParamSessionCreateProject, false).
		Param(paramClone, clitext.CmdParamSessionCreateClone, false).CredentialURL().
		Param(paramCmd, clitext.CmdParamSessionCreateCmd, false).CommandLine().
		Param(paramBackend, clitext.CmdParamSessionCreateBackend, false).
		Param(paramVendor, clitext.CmdParamAgentCreateBackend, false).
		Param(paramModel, clitext.CmdParamSessionCreateModel, false).
		Param(paramEffort, clitext.CmdParamSessionCreateEffort, false).
		Param(paramGateways, clitext.CmdParamSessionCreateGateways, false).
		Param(paramTerminalOnly, clitext.CmdParamSessionCreateTerminalOnly, false).
		Param(paramShared, clitext.CmdParamSessionCreateShared, false).
		Param(paramAgent, clitext.CmdParamSessionCreateAgent, false).
		Param(paramNoAgent, clitext.CmdParamSessionCreateNoAgent, false).
		Param(paramAccount, clitext.CmdParamSessionCreateAccount, false).
		Param(paramConnection, clitext.CmdParamSessionCreateConnection, false).
		Param(paramHost, clitext.CmdParamSessionCreateHost, false).
		Param(paramApprovals, clitext.CmdParamSessionCreateApprovals, false).
		Param(paramMemoryProject, clitext.CmdParamSessionCreateMemoryProject, false).
		Param(paramMemoryAgent, clitext.CmdParamSessionCreateMemoryAgent, false).
		Param(paramProjectPinned, clitext.CmdParamSessionCreateProjectPinned, false).
		Param(paramExtractor, clitext.CmdParamSessionCreateExtractor, false).
		Param(paramJournal, clitext.CmdParamSessionCreateJournal, false).
		Param(paramConsolidate, clitext.CmdParamSessionCreateConsolidateEvery, false).
		Param(paramLanguage, clitext.CmdParamSessionCreateLang, false).
		Param(paramBase, clitext.CmdParamSessionCreateBase, false).
		Param(paramBranch, clitext.CmdParamSessionCreateBranch, false).
		Param(paramWorktree, clitext.CmdParamSessionCreateWorktree, false).
		Param(paramRepo, clitext.CmdParamSessionCreateRepo, false).
		Param(paramParent, clitext.CmdParamSessionCreateParent, false).
		Param(string(budget.CostCap), clitext.CmdParamSessionCreateCostCap, false).
		Param(string(budget.TokCap), clitext.CmdParamSessionCreateTokCap, false).
		Param(string(budget.CohortCostCap), clitext.CmdParamSessionCreateCohortCostCap, false).
		Param(string(budget.CohortTokCap), clitext.CmdParamSessionCreateCohortTokCap, false)
}

func (n LifecycleNeeds) create(ctx context.Context, input command.Input) (contracts.Result, error) {
	wanted, err := n.wantedSession(input)
	if err != nil {
		return contracts.Result{}, err
	}
	created, err := n.Desk.Create(ctx, wanted)
	if err != nil {
		return contracts.Result{}, n.onOption(err)
	}
	return contracts.DataResult(n.text(clitext.SessionRunning, clitext.Params{
		clitext.ParamChannel:   created.Shown,
		clitext.ParamBanner:    n.banner(created),
		clitext.ParamApprovals: n.gapNote(created.Session.Name, created.Gap, clitext.SessionApprovalsUnenforced),
	})), nil
}

// CheckPayment reports the project, host or account refusal that a create with input would meet, without creating anything.
func (n LifecycleNeeds) CheckPayment(ctx context.Context, input command.Input) error {
	return n.Desk.CheckPayment(ctx, lifecycle.Wanted{
		Launch:  wantedLaunch(input),
		Host:    strings.TrimSpace(input.Get(paramHost)),
		Project: input.Get(paramProject),
		Account: input.Get(paramAccount),
	})
}

func (n LifecycleNeeds) wantedSession(input command.Input) (lifecycle.Wanted, error) {
	raw, given := input.Lookup(paramName)
	if !given {
		return lifecycle.Wanted{}, errMissingName
	}
	name := slug.Of(raw)
	if name == "" {
		return lifecycle.Wanted{}, n.invalid(paramName, raw, clitext.SessionHintName, nil)
	}
	options, err := n.wantedOptions(input)
	if err != nil {
		return lifecycle.Wanted{}, err
	}
	lang, err := n.wantedLanguage(input)
	if err != nil {
		return lifecycle.Wanted{}, err
	}
	return lifecycle.Wanted{
		Name:       name,
		Talks:      home.Wish{Under: input.Get(paramUnder), Adopted: input.Get(paramChannel), Terminal: input.Bool(paramTerminalOnly)},
		Launch:     wantedLaunch(input),
		Options:    options,
		CostGiven:  input.Get(string(budget.CostCap)) != "",
		Gateways:   input.Get(paramGateways),
		Host:       strings.TrimSpace(input.Get(paramHost)),
		Project:    input.Get(paramProject),
		Repository: input.Get(paramRepo),
		Clone:      input.Get(paramClone),
		Branch:     input.Get(paramBranch),
		Base:       input.Get(paramBase),
		Shared:     input.Bool(paramShared),
		Worktree:   input.Get(paramWorktree),
		Account:    input.Get(paramAccount),
		Connection: input.Get(paramConnection),
		Approvals:  strings.TrimSpace(input.Get(paramApprovals)),
		Language:   lang,
	}, nil
}

func wantedLaunch(input command.Input) launch.Wish {
	return launch.Wish{
		Cmd:     input.Get(paramCmd),
		Backend: input.Get(paramBackend),
		Agent:   input.Get(paramAgent),
		NoAgent: input.Bool(paramNoAgent),
		Vendor:  input.Get(paramVendor),
		Model:   input.Get(paramModel),
		Effort:  input.Get(paramEffort),
	}
}

func (n LifecycleNeeds) wantedOptions(input command.Input) (lifecycle.Options, error) {
	every, err := n.turnsBetweenConsolidations(input.Get(paramConsolidate))
	if err != nil {
		return lifecycle.Options{}, err
	}
	asked, err := BudgetChange(input)
	if err != nil {
		return lifecycle.Options{}, err
	}
	return lifecycle.Options{
		Parent:           input.Get(paramParent),
		MemoryProject:    input.Get(paramMemoryProject),
		MemoryAgent:      input.Get(paramMemoryAgent),
		ProjectPinned:    input.Bool(paramProjectPinned),
		Extractor:        input.Get(paramExtractor),
		Journal:          input.Get(paramJournal),
		ConsolidateEvery: every,
		Caps: lifecycle.Caps{
			Cost:         valueOrZero(asked.Cost),
			Tokens:       valueOrZero(asked.Tokens),
			CohortCost:   valueOrZero(asked.CohortCost),
			CohortTokens: valueOrZero(asked.CohortTokens),
		},
	}, nil
}

func valueOrZero[N float64 | uint64](asked *N) N {
	if asked == nil {
		return 0
	}
	return *asked
}

func (n LifecycleNeeds) turnsBetweenConsolidations(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	turns, err := strconv.Atoi(raw)
	if err != nil || turns < 0 {
		return 0, n.invalid(paramConsolidate, raw, clitext.SessionHintConsolidate, nil)
	}
	return turns, nil
}

func (n LifecycleNeeds) wantedLanguage(input command.Input) (string, error) {
	raw := strings.TrimSpace(input.Get(paramLanguage))
	if raw == "" {
		return "", nil
	}
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		return "", n.invalid(paramLanguage, raw, clitext.SessionHintChoice, clitext.Params{clitext.ParamChoices: clitext.Choices(language.Tags()).Text(n.Language())})
	}
	return lang.String(), nil
}

func (n LifecycleNeeds) banner(created lifecycle.Created) string {
	lang, err := i18n.ParseLanguage(created.Session.Language)
	if err != nil {
		lang = i18n.Resolve(n.Language())
	}
	words := n.Messages.For(lang)
	var lines []string
	if created.Session.Host != "" {
		lines = append(lines, words.Text(clitext.SessionHostBanner, clitext.Params{
			clitext.ParamHost:    created.Session.Host,
			clitext.ParamAccount: accountlist.Label(words, created.Session.Account),
		}))
	}
	if created.Homeless {
		lines = append(lines, words.Text(clitext.SessionNoProjectBanner, nil))
	}
	for _, notice := range created.Notices {
		if line := clitext.RenderNotice(lang, notice); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (n LifecycleNeeds) gapNote(session string, gap *lifecycle.ApprovalGap, unenforced clitext.Key) string {
	if gap == nil {
		return ""
	}
	switch gap.Kind {
	case lifecycle.Unenforced:
		lang := n.Language()
		reason, _ := n.Messages.ErrorText(lang, gap.Why)
		return "\n\n" + n.text(unenforced, clitext.Params{clitext.ParamVendor: quoted(n.Messages.BackendName(lang, gap.Vendor)), clitext.ParamWhy: reason, clitext.ParamName: session})
	case lifecycle.HookFailed:
		return "\n\n" + n.text(clitext.SessionApprovalsHookFailed, clitext.Params{clitext.ParamName: session}) + n.causeDetail(gap.Why)
	case lifecycle.NoFolder:
		return "\n\n" + n.text(clitext.SessionApprovalsShared, clitext.Params{clitext.ParamName: session})
	case lifecycle.RemoteWithoutAgent:
		return "\n\n" + n.text(clitext.SessionApprovalsRemoteNoAgent, clitext.Params{clitext.ParamName: session})
	}
	return ""
}
