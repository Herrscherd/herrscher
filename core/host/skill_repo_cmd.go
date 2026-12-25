package host

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	skillRepoVerbGroup    = "repo"
	skillRepoVerbFollow   = "follow"
	skillRepoVerbList     = "list"
	skillRepoVerbUnfollow = "unfollow"
	skillRepoVerbCheck    = "check"
	skillParamRepoRef     = "ref"
	skillParamRepoPath    = "path"
	skillParamRepoYes     = "yes"
	skillRepoWorkDir      = "skill-repos"
)

type repoRefusalView struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type repoView struct {
	ID         int               `json:"id"`
	Origin     string            `json:"origin"`
	Ref        string            `json:"ref,omitempty"`
	Path       string            `json:"path,omitempty"`
	Owner      string            `json:"owner"`
	Checked    string            `json:"checked,omitempty"`
	Commit     string            `json:"commit,omitempty"`
	Error      string            `json:"error,omitempty"`
	Created    []string          `json:"created,omitempty"`
	Adopted    []string          `json:"adopted,omitempty"`
	Announced  []string          `json:"announced,omitempty"`
	Proposed   []string          `json:"proposed,omitempty"`
	Unchanged  []string          `json:"unchanged,omitempty"`
	Collisions []string          `json:"collisions,omitempty"`
	Refused    []repoRefusalView `json:"refused,omitempty"`
	Warned     []repoRefusalView `json:"warned,omitempty"`
	Missing    []string          `json:"missing,omitempty"`
}

func skillRepoCommands(verbs skillLibraryVerbs, name func(string) contracts.Name) []contracts.Command {
	return []contracts.Command{
		contracts.Group(name(skillRepoVerbGroup),
			contracts.Leaf(name(skillRepoVerbFollow), contracts.EffectWrite, verbs.repoFollow).Role(contracts.RoleOwner).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
				ValueParam(skillParamRepoRef, clitext.CmdParamSkillRepoRef, false).
				ValueParam(skillParamRepoPath, clitext.CmdParamSkillRepoPath, false).
				ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
				Param(skillParamRepoYes, clitext.CmdParamSkillRepoYes, false),
			contracts.Leaf(name(skillRepoVerbList), contracts.EffectRead, verbs.repoList).Access(skillResource).Sessions(contracts.SessionNever),
			contracts.Leaf(name(skillRepoVerbUnfollow), contracts.EffectWrite, verbs.repoUnfollow).Role(contracts.RoleOwner).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever),
			contracts.Leaf(name(skillRepoVerbCheck), contracts.EffectWrite, verbs.repoCheck).Role(contracts.RoleOwner).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
				Param(skillParamRepoYes, clitext.CmdParamSkillRepoYes, false),
		),
	}
}

func (v skillLibraryVerbs) repoFollow(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, err := v.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	follow, err := v.repoFollowOf(actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(skillParamRepoYes)
	opts, err := v.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	service := v.repoService()
	if !yes {
		report, previewErr := service.Preview(ctx, follow, opts)
		if previewErr != nil {
			return contracts.Result{}, v.repoFault(previewErr, 0)
		}
		return v.reportResult(clitext.HostSkillRepoDryRun, nil, repoWithReport(repoView{}, report)), nil
	}
	outcome, err := service.Follow(ctx, follow, opts)
	if err != nil {
		return contracts.Result{}, v.repoFault(err, 0)
	}
	if outcome.Err != nil {
		return contracts.Result{}, v.repoFault(outcome.Err, outcome.Follow.ID)
	}
	params := clitext.Params{clitext.ParamID: outcome.Follow.ID, clitext.ParamCommit: outcome.Report.Commit}
	return v.reportResult(clitext.HostSkillRepoFollowed, params, repoWithReport(v.repoViewOf(outcome.Follow), outcome.Report)), nil
}

func (v skillLibraryVerbs) repoFollowOf(actor authz.Actor, input contracts.Input) (skilllibrary.Follow, error) {
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
	if err != nil {
		return skilllibrary.Follow{}, err
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return skilllibrary.Follow{}, skillLibraryError(v.messages, true, "", 0, err)
	}
	return skilllibrary.Follow{
		Origin: cli.FirstOperand("", input.Rest),
		Ref:    strings.TrimSpace(input.Get(skillParamRepoRef)),
		Path:   strings.TrimSpace(input.Get(skillParamRepoPath)),
		Owner:  owner,
		By:     author,
	}, nil
}

func (v skillLibraryVerbs) reportResult(header clitext.Key, params clitext.Params, view repoView) contracts.Result {
	lang := v.lang()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.repoReportText(lang, v.textIn(lang, header, params), view), nil
	})
}

func (v skillLibraryVerbs) repoList(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	if !skillActorOf(ctx, v.store).IsLocal() {
		return contracts.Result{}, skillFailure(v.messages, nil, clitext.HostFaultSkillRepoLocal, nil)
	}
	follows, err := skillLibraryOf(v.store).Follows()
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, true, "", 0, err)
	}
	views := make([]repoView, 0, len(follows))
	for index := range follows {
		views = append(views, v.repoViewOf(follows[index]))
	}
	lang := v.lang()
	return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
		return v.repoListText(lang, views), nil
	}), nil
}

func (v skillLibraryVerbs) repoUnfollow(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if _, err := v.repoWriter(ctx); err != nil {
		return contracts.Result{}, err
	}
	followID, err := v.repoIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := v.repoService().Unfollow(ctx, followID); err != nil {
		return contracts.Result{}, v.repoFault(err, followID)
	}
	lang := v.lang()
	return cli.Rendered(repoView{ID: followID}, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.textIn(lang, clitext.HostSkillRepoUnfollowed, clitext.Params{clitext.ParamID: followID}), nil
	}), nil
}

func (v skillLibraryVerbs) repoCheck(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, err := v.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(skillParamRepoYes)
	opts, err := v.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	service := v.repoService()
	lang := v.lang()
	if strings.TrimSpace(cli.FirstOperand("", input.Rest)) == "" {
		outcomes, checkErr := service.CheckAll(ctx, opts)
		if checkErr != nil {
			return contracts.Result{}, v.repoFault(checkErr, 0)
		}
		views, texts := v.checkedAll(lang, outcomes)
		return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
			if len(texts) == 0 {
				return v.textIn(lang, clitext.HostSkillRepoNone, nil), nil
			}
			return strings.Join(texts, "\n"), nil
		}), nil
	}
	followID, err := v.repoIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	outcome, err := service.Check(ctx, followID, opts)
	if err != nil {
		return contracts.Result{}, v.repoFault(err, followID)
	}
	if outcome.Err != nil {
		return contracts.Result{}, v.repoFault(outcome.Err, followID)
	}
	params := clitext.Params{clitext.ParamID: followID, clitext.ParamCommit: outcome.Report.Commit}
	return v.reportResult(clitext.HostSkillRepoChecked, params, repoWithReport(v.repoViewOf(outcome.Follow), outcome.Report)), nil
}

func (v skillLibraryVerbs) checkedAll(lang i18n.Language, outcomes []skillrepo.Outcome) ([]repoView, []string) {
	views := make([]repoView, 0, len(outcomes))
	texts := make([]string, 0, len(outcomes))
	for index := range outcomes {
		view, text := v.checkedText(lang, outcomes[index])
		views = append(views, view)
		texts = append(texts, text)
	}
	return views, texts
}

func (v skillLibraryVerbs) checkedText(lang i18n.Language, outcome skillrepo.Outcome) (repoView, string) {
	if outcome.Err != nil {
		view := v.repoViewOf(outcome.Follow)
		view.Error = string(skillrepo.FaultOf(outcome.Err))
		return view, v.repoLineText(lang, view)
	}
	view := repoWithReport(v.repoViewOf(outcome.Follow), outcome.Report)
	header := v.textIn(lang, clitext.HostSkillRepoChecked, clitext.Params{clitext.ParamID: outcome.Follow.ID, clitext.ParamCommit: outcome.Report.Commit})
	return view, v.repoReportText(lang, header, view)
}

func (v skillLibraryVerbs) repoService() *skillrepo.Service {
	dir := filepath.Join(filepath.Dir(statePathOf(v.store)), skillRepoWorkDir)
	return skillrepo.NewService(skillLibraryOf(v.store), dir, skillrepo.DefaultLimits(), nil)
}

func (v skillLibraryVerbs) repoWriter(ctx context.Context) (authz.Actor, error) {
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return authz.Actor{}, err
	}
	if !actor.IsLocal() {
		return authz.Actor{}, skillFailure(v.messages, nil, clitext.HostFaultSkillRepoLocal, nil)
	}
	return actor, nil
}

func (v skillLibraryVerbs) repoOptions(actor authz.Actor, create bool) (skillrepo.Options, error) {
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return skillrepo.Options{}, skillLibraryError(v.messages, true, "", 0, err)
	}
	return skillrepo.Options{
		Author:       author,
		Create:       create,
		CreatePermit: skillCreatePermit(v.store, actor),
		Permit:       skillPermit(v.store, actor, nil),
	}, nil
}

func (v skillLibraryVerbs) repoIDOf(input contracts.Input) (int, error) {
	raw := cli.FirstOperand("", input.Rest)
	followID, err := strconv.Atoi(raw)
	if err != nil || followID <= 0 {
		return 0, skillFailure(v.messages, err, clitext.HostFaultSkillRepoID, nil)
	}
	return followID, nil
}

func (v skillLibraryVerbs) repoFault(err error, followID int) error {
	fault := skillrepo.FaultOf(err)
	if fault == skillrepo.FaultStorage {
		return skillLibraryError(v.messages, true, "", 0, err)
	}
	key := skillRepoFaultKey(fault)
	return skillFailure(v.messages, err, key, repoFaultParams(key, followID))
}

func skillRepoFaultKey(fault skillrepo.Fault) clitext.Key {
	switch fault {
	case skillrepo.FaultOrigin:
		return clitext.HostFaultSkillRepoOrigin
	case skillrepo.FaultRef:
		return clitext.HostFaultSkillRepoRef
	case skillrepo.FaultPath:
		return clitext.HostFaultSkillRepoPath
	case skillrepo.FaultRelative:
		return clitext.HostFaultSkillRepoRelative
	case skillrepo.FaultLarge:
		return clitext.HostFaultSkillRepoLarge
	case skillrepo.FaultCheckout:
		return clitext.HostFaultSkillRepoCheckout
	case skillrepo.FaultDuplicate:
		return clitext.HostFaultSkillRepoDuplicate
	case skillrepo.FaultLimit:
		return clitext.HostFaultSkillRepoLimit
	case skillrepo.FaultUnknown:
		return clitext.HostFaultSkillRepoUnknown
	case skillrepo.FaultBusy:
		return clitext.HostFaultSkillRepoBusy
	}
	return clitext.HostFaultSkillStorage
}

func repoFaultParams(key clitext.Key, followID int) clitext.Params {
	if key == clitext.HostFaultSkillRepoUnknown {
		return clitext.Params{clitext.ParamID: followID}
	}
	return nil
}

func repoWithReport(view repoView, report skillrepo.Report) repoView {
	view.Commit = report.Commit
	view.Created = report.Created
	view.Adopted = report.Adopted
	view.Announced = report.Announced
	view.Proposed = report.Proposed
	view.Unchanged = report.Unchanged
	view.Collisions = report.Collisions
	view.Missing = report.Missing
	for index := range report.Refused {
		view.Refused = append(view.Refused, repoRefusalView{Name: report.Refused[index].Name, Reason: refusalReason(report.Refused[index].Err)})
	}
	for index := range report.Warnings {
		view.Warned = append(view.Warned, repoRefusalView{Name: report.Warnings[index].Name, Reason: warningLocations(report.Warnings[index].Findings)})
	}
	return view
}

func warningLocations(findings []skills.Finding) string {
	locations := make([]string, 0, len(findings))
	for index := range findings {
		locations = append(locations, findings[index].File+":"+strconv.Itoa(findings[index].Line))
	}
	return strings.Join(locations, ", ")
}

func refusalReason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (v skillLibraryVerbs) repoViewOf(follow skilllibrary.Follow) repoView {
	return repoView{
		ID:      follow.ID,
		Origin:  follow.Origin,
		Ref:     follow.Ref,
		Path:    follow.Path,
		Owner:   skillOwnerLabel(v.store, follow.Owner),
		Checked: repoInstant(follow.Checked),
		Commit:  follow.Commit,
		Error:   follow.Error,
	}
}

func repoInstant(instant time.Time) string {
	if instant.IsZero() {
		return ""
	}
	return instant.Format(time.RFC3339)
}

func (v skillLibraryVerbs) repoReportText(lang i18n.Language, header string, view repoView) string {
	lines := []string{header}
	parts := []struct {
		key   clitext.Key
		names []string
	}{
		{clitext.HostSkillRepoCreated, view.Created},
		{clitext.HostSkillRepoAdopted, view.Adopted},
		{clitext.HostSkillRepoAnnounced, view.Announced},
		{clitext.HostSkillRepoProposed, view.Proposed},
		{clitext.HostSkillRepoUnchanged, view.Unchanged},
		{clitext.HostSkillRepoCollision, view.Collisions},
		{clitext.HostSkillRepoMissing, view.Missing},
	}
	for index := range parts {
		if len(parts[index].names) > 0 {
			lines = append(lines, v.printedIn(lang, parts[index].key, clitext.Params{clitext.ParamNames: strings.Join(parts[index].names, ", ")}))
		}
	}
	for index := range view.Refused {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillRepoRefused, clitext.Params{
			clitext.ParamName:   view.Refused[index].Name,
			clitext.ParamReason: view.Refused[index].Reason,
		}))
	}
	for index := range view.Warned {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillRepoWarned, clitext.Params{
			clitext.ParamName:   view.Warned[index].Name,
			clitext.ParamReason: view.Warned[index].Reason,
		}))
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) repoListText(lang i18n.Language, views []repoView) string {
	if len(views) == 0 {
		return v.textIn(lang, clitext.HostSkillRepoNone, nil)
	}
	lines := make([]string, 0, len(views))
	for index := range views {
		lines = append(lines, v.repoLineText(lang, views[index]))
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) repoLineText(lang i18n.Language, view repoView) string {
	row := v.repoRowText(lang, view)
	if view.Error == "" {
		return row
	}
	return v.printedIn(lang, clitext.HostSkillRepoFailed, clitext.Params{
		clitext.ParamRow:   row,
		clitext.ParamError: v.faultText(lang, view.Error, view.ID),
	})
}

func (v skillLibraryVerbs) repoRowText(lang i18n.Language, view repoView) string {
	ref := view.Ref
	if ref == "" {
		ref = v.textIn(lang, clitext.HostSkillRepoDefaultRef, nil)
	}
	path := view.Path
	if path == "" {
		path = v.textIn(lang, clitext.HostSkillRepoWholeRepo, nil)
	}
	when := view.Checked
	if when == "" {
		when = v.textIn(lang, clitext.HostSkillRepoNever, nil)
	}
	commit := view.Commit
	if commit == "" {
		commit = v.textIn(lang, clitext.HostSkillRepoNotRead, nil)
	}
	return v.printedIn(lang, clitext.HostSkillRepoRow, clitext.Params{
		clitext.ParamID:     view.ID,
		clitext.ParamOrigin: view.Origin,
		clitext.ParamRef:    ref,
		clitext.ParamPath:   path,
		clitext.ParamOwner:  view.Owner,
		clitext.ParamWhen:   when,
		clitext.ParamCommit: commit,
	})
}

func (v skillLibraryVerbs) faultText(lang i18n.Language, fault string, followID int) string {
	key := skillRepoFaultKey(skillrepo.Fault(fault))
	return v.textIn(lang, key, repoFaultParams(key, followID))
}
