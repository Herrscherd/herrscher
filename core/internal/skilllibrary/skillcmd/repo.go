package skillcmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
)

const (
	repoGroupName    = "repo"
	repoVerbFollow   = "follow"
	repoVerbList     = "list"
	repoVerbUnfollow = "unfollow"
	repoVerbCheck    = "check"
	paramRepoRef     = "ref"
	paramRepoPath    = "path"
	paramRepoYes     = "yes"
)

func repoGroup(deps commands, failures *[]error) command.GroupNode {
	name := func(verb string) command.Name { return cli.TreeName(verb, failures) }
	limits := skillrepo.DefaultLimits()
	return command.Group(
		name(repoGroupName),
		command.Leaf(name(repoVerbFollow), contracts.EffectWrite, deps.repoFollow).Role(contracts.RoleOwner).Access(resource).Sessions(command.SessionNever).Stewards(command.SessionNever).
			Bound(limits.OneBound()).
			ValueParam(paramRepoRef, clitext.CmdParamSkillRepoRef, false).
			ValueParam(paramRepoPath, clitext.CmdParamSkillRepoPath, false).
			ValueParam(paramOwner, clitext.CmdParamSkillOwner, false).
			Param(paramRepoYes, clitext.CmdParamSkillRepoYes, false),
		command.Leaf(name(repoVerbList), contracts.EffectRead, deps.repoList).Role(contracts.RoleOwner).Access(resource).Sessions(command.SessionNever).Stewards(command.SessionNever),
		command.Leaf(name(repoVerbUnfollow), contracts.EffectWrite, deps.repoUnfollow).Role(contracts.RoleOwner).Access(resource).Sessions(command.SessionNever).Stewards(command.SessionNever).
			Bound(limits.OneBound()),
		command.Leaf(name(repoVerbCheck), contracts.EffectWrite, deps.repoCheck).Role(contracts.RoleOwner).Access(resource).Sessions(command.SessionNever).Stewards(command.SessionNever).
			Bound(limits.AllBound()).
			Param(paramRepoYes, clitext.CmdParamSkillRepoYes, false),
	)
}

func (c commands) repoFollow(ctx context.Context, input command.Input) (contracts.Result, error) {
	actor, err := c.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	follow, err := c.repoFollowOf(actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(paramRepoYes)
	opts, err := c.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.Language()
	if !yes {
		report, previewErr := c.Repos.Preview(ctx, follow, opts)
		if previewErr != nil {
			return contracts.Result{}, c.repoFault(previewErr, 0)
		}
		return c.reportResult(clitext.HostSkillRepoDryRun, nil, c.repoWithReport(lang, repoView{}, report)), nil
	}
	outcome, err := c.Repos.Follow(ctx, follow, opts)
	if err != nil {
		return contracts.Result{}, c.repoFault(err, 0)
	}
	if outcome.Err != nil {
		return contracts.Result{}, c.repoFault(outcome.Err, outcome.Follow.ID)
	}
	params := clitext.Params{clitext.ParamID: outcome.Follow.ID, clitext.ParamCommit: outcome.Report.Commit}
	return c.reportResult(clitext.HostSkillRepoFollowed, params, c.repoWithReport(lang, c.repoViewOf(actor, outcome.Follow), outcome.Report)), nil
}

func (c commands) repoFollowOf(actor authz.Actor, input command.Input) (skilllibrary.Follow, error) {
	origin := cli.FirstOperand("", input.Rest)
	if origin == "" {
		return skilllibrary.Follow{}, c.failure(nil, clitext.HostFaultSkillRepoOriginMissing, nil)
	}
	owner, err := c.ownerOf(actor, input.Get(paramOwner))
	if err != nil {
		return skilllibrary.Follow{}, err
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return skilllibrary.Follow{}, c.fault("", 0, err)
	}
	return skilllibrary.Follow{
		Origin: origin,
		Ref:    strings.TrimSpace(input.Get(paramRepoRef)),
		Path:   strings.TrimSpace(input.Get(paramRepoPath)),
		Owner:  owner,
		By:     author,
	}, nil
}

func (c commands) reportResult(header clitext.Key, params clitext.Params, view repoView) contracts.Result {
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.repoReportText(lang, c.textIn(lang, header, params), view), nil
	})
}

func (c commands) repoList(ctx context.Context, _ command.Input) (contracts.Result, error) {
	actor := c.reader(ctx)
	if !actor.IsLocal() {
		return contracts.Result{}, c.failure(nil, clitext.HostFaultSkillRepoLocal, nil)
	}
	follows, err := c.Repos.Follows()
	if err != nil {
		return contracts.Result{}, c.fault("", 0, err)
	}
	views := make([]repoView, 0, len(follows))
	for index := range follows {
		views = append(views, c.repoViewOf(actor, follows[index]))
	}
	lang := c.Language()
	return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.repoListText(lang, views), nil
	}), nil
}

func (c commands) repoUnfollow(ctx context.Context, input command.Input) (contracts.Result, error) {
	if _, err := c.repoWriter(ctx); err != nil {
		return contracts.Result{}, err
	}
	followID, err := c.repoIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.Repos.Unfollow(ctx, followID); err != nil {
		return contracts.Result{}, c.repoFault(err, followID)
	}
	lang := c.Language()
	return cli.Rendered(repoView{ID: followID}, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.textIn(lang, clitext.HostSkillRepoUnfollowed, clitext.Params{clitext.ParamID: followID}), nil
	}), nil
}

func (c commands) repoCheck(ctx context.Context, input command.Input) (contracts.Result, error) {
	actor, err := c.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(paramRepoYes)
	opts, err := c.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.Language()
	if strings.TrimSpace(cli.FirstOperand("", input.Rest)) == "" {
		outcomes, checkErr := c.Repos.CheckAll(ctx, opts)
		if checkErr != nil {
			return contracts.Result{}, c.repoFault(checkErr, 0)
		}
		views, texts := c.checkedAll(actor, lang, outcomes)
		return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
			if len(texts) == 0 {
				return c.textIn(lang, clitext.HostSkillRepoNone, nil), nil
			}
			return strings.Join(texts, "\n"), nil
		}), nil
	}
	followID, err := c.repoIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	outcome, err := c.Repos.Check(ctx, followID, opts)
	if err != nil {
		return contracts.Result{}, c.repoFault(err, followID)
	}
	if outcome.Err != nil {
		return contracts.Result{}, c.repoFault(outcome.Err, followID)
	}
	params := clitext.Params{clitext.ParamID: followID, clitext.ParamCommit: outcome.Report.Commit}
	return c.reportResult(clitext.HostSkillRepoChecked, params, c.repoWithReport(lang, c.repoViewOf(actor, outcome.Follow), outcome.Report)), nil
}

func (c commands) checkedAll(actor authz.Actor, lang i18n.Language, outcomes []skillrepo.Outcome) ([]repoView, []string) {
	views := make([]repoView, 0, len(outcomes))
	texts := make([]string, 0, len(outcomes))
	for index := range outcomes {
		view, text := c.checkedText(actor, lang, outcomes[index])
		views = append(views, view)
		texts = append(texts, text)
	}
	return views, texts
}

func (c commands) checkedText(actor authz.Actor, lang i18n.Language, outcome skillrepo.Outcome) (repoView, string) {
	if outcome.Err != nil {
		view := c.repoViewOf(actor, outcome.Follow)
		view.Error = string(skillrepo.FaultOf(outcome.Err))
		view.ErrorText = c.faultText(lang, view.Error, view.ID)
		return view, c.repoLineText(lang, view)
	}
	view := c.repoWithReport(lang, c.repoViewOf(actor, outcome.Follow), outcome.Report)
	header := c.textIn(lang, clitext.HostSkillRepoChecked, clitext.Params{clitext.ParamID: outcome.Follow.ID, clitext.ParamCommit: outcome.Report.Commit})
	return view, c.repoReportText(lang, header, view)
}

func (c commands) repoWriter(ctx context.Context) (authz.Actor, error) {
	actor, err := c.writer(ctx)
	if err != nil {
		return authz.Actor{}, err
	}
	if !actor.IsLocal() {
		return authz.Actor{}, c.failure(nil, clitext.HostFaultSkillRepoLocal, nil)
	}
	return actor, nil
}

func (c commands) repoOptions(actor authz.Actor, create bool) (skillrepo.Options, error) {
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return skillrepo.Options{}, c.fault("", 0, err)
	}
	createPermit, changePermit := c.Desk.Permits(actor)
	return skillrepo.Options{
		Author:       author,
		Create:       create,
		CreatePermit: createPermit,
		Permit:       changePermit,
	}, nil
}

func (c commands) repoIDOf(input command.Input) (int, error) {
	raw := cli.FirstOperand("", input.Rest)
	if raw == "" {
		return 0, c.failure(nil, clitext.HostFaultSkillRepoIDMissing, nil)
	}
	followID, err := strconv.Atoi(raw)
	if err != nil || followID <= 0 {
		return 0, c.failure(err, clitext.HostFaultSkillRepoID, nil)
	}
	return followID, nil
}

func (c commands) repoFault(err error, followID int) error {
	fault := skillrepo.FaultOf(err)
	if fault == skillrepo.FaultStorage {
		return c.fault("", 0, err)
	}
	key := skillRepoFaultKey(fault)
	return c.failure(err, key, repoFaultParams(key, followID))
}
