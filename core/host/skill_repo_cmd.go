package host

import (
	"context"
	"errors"
	"os"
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
	skillRepoCheckout     = "repo"
	skillRepoCheckoutPre  = "checkout-"
	skillRepoDirMode      = 0o700
)

type repoFaultMapping struct {
	cause error
	key   clitext.Key
}

func skillRepoFaultMappings() []repoFaultMapping {
	return []repoFaultMapping{
		{skillrepo.ErrOriginRefused, clitext.HostFaultSkillRepoOrigin},
		{skillrepo.ErrRefRefused, clitext.HostFaultSkillRepoRef},
		{skillrepo.ErrPathRefused, clitext.HostFaultSkillRepoPath},
		{skillrepo.ErrRepoTooLarge, clitext.HostFaultSkillRepoLarge},
		{skillrepo.ErrCheckout, clitext.HostFaultSkillRepoCheckout},
		{skilllibrary.ErrDuplicateFollow, clitext.HostFaultSkillRepoDuplicate},
		{skilllibrary.ErrTooManyFollows, clitext.HostFaultSkillRepoLimit},
		{skilllibrary.ErrTooManyFollowedSkills, clitext.HostFaultSkillRepoLimit},
		{skilllibrary.ErrUnknownFollow, clitext.HostFaultSkillRepoUnknown},
	}
}

type repoReportView struct {
	ID         int      `json:"id"`
	Commit     string   `json:"commit"`
	Created    []string `json:"created,omitempty"`
	Announced  []string `json:"announced,omitempty"`
	Proposed   []string `json:"proposed,omitempty"`
	Unchanged  []string `json:"unchanged,omitempty"`
	Collisions []string `json:"collisions,omitempty"`
	Refused    []string `json:"refused,omitempty"`
	Missing    []string `json:"missing,omitempty"`
}

type repoFollowView struct {
	ID     int    `json:"id"`
	Origin string `json:"origin"`
	Ref    string `json:"ref,omitempty"`
	Path   string `json:"path,omitempty"`
	Commit string `json:"commit,omitempty"`
	Error  string `json:"error,omitempty"`
}

func skillRepoCommands(verbs skillLibraryVerbs, name func(string) contracts.Name) []contracts.Command {
	return []contracts.Command{
		contracts.Group(name(skillRepoVerbGroup),
			contracts.Leaf(name(skillRepoVerbFollow), contracts.EffectWrite, verbs.repoFollow).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
				ValueParam(skillParamRepoRef, clitext.CmdParamSkillRepoRef, false).
				ValueParam(skillParamRepoPath, clitext.CmdParamSkillRepoPath, false).
				ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
				Param(skillParamRepoYes, clitext.CmdParamSkillRepoYes, false),
			contracts.Leaf(name(skillRepoVerbList), contracts.EffectRead, verbs.repoList).Access(skillResource).Sessions(contracts.SessionReads),
			contracts.Leaf(name(skillRepoVerbUnfollow), contracts.EffectWrite, verbs.repoUnfollow).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever),
			contracts.Leaf(name(skillRepoVerbCheck), contracts.EffectWrite, verbs.repoCheck).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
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
	lib := skillLibraryOf(v.store)
	if duplicateErr := v.repoDuplicate(lib, follow); duplicateErr != nil {
		return contracts.Result{}, duplicateErr
	}
	_, yes := input.Lookup(skillParamRepoYes)
	var result contracts.Result
	err = v.withCheckout(ctx, follow.Origin, follow.Ref, follow.Path, func(checkout, commit string) error {
		var checkoutErr error
		result, checkoutErr = v.followCheckout(ctx, actor, lib, follow, checkout, commit, yes)
		return checkoutErr
	})
	return result, err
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

func (v skillLibraryVerbs) followCheckout(ctx context.Context, actor authz.Actor, lib *skilllibrary.Library, follow skilllibrary.Follow, checkout, commit string, yes bool) (contracts.Result, error) {
	opts, err := v.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	if !yes {
		return v.dryRunResult(ctx, lib, follow, checkout, commit, opts)
	}
	return v.recordFollow(ctx, lib, follow, checkout, commit, opts)
}

func (v skillLibraryVerbs) dryRunResult(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, checkout, commit string, opts skillrepo.Options) (contracts.Result, error) {
	_, report, err := skillrepo.Sync(ctx, lib, follow, checkout, commit, opts)
	if err != nil {
		return contracts.Result{}, err
	}
	return v.reportResult(clitext.HostSkillRepoDryRun, nil, repoReportOf(0, report)), nil
}

func (v skillLibraryVerbs) recordFollow(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, checkout, commit string, opts skillrepo.Options) (contracts.Result, error) {
	added, err := lib.AddFollow(ctx, follow)
	if err != nil {
		return contracts.Result{}, err
	}
	next, report, err := skillrepo.Sync(ctx, lib, added, checkout, commit, opts)
	if err != nil {
		if saveErr := markRepoFailure(ctx, lib, added, err); saveErr != nil {
			return contracts.Result{}, saveErr
		}
		return contracts.Result{}, v.repoFault(err, added.ID)
	}
	next.Checked, next.Error = time.Now(), ""
	if saveErr := lib.SaveFollow(ctx, next); saveErr != nil {
		return contracts.Result{}, saveErr
	}
	params := clitext.Params{clitext.ParamID: next.ID, clitext.ParamCommit: commit}
	return v.reportResult(clitext.HostSkillRepoFollowed, params, repoReportOf(next.ID, report)), nil
}

func (v skillLibraryVerbs) reportResult(header clitext.Key, params clitext.Params, view repoReportView) contracts.Result {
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
	views := make([]repoFollowView, 0, len(follows))
	for index := range follows {
		views = append(views, repoFollowViewOf(follows[index]))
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
	if err := skillLibraryOf(v.store).RemoveFollow(ctx, followID); err != nil {
		return contracts.Result{}, v.repoFault(err, followID)
	}
	lang := v.lang()
	return cli.Rendered(repoFollowView{ID: followID}, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.textIn(lang, clitext.HostSkillRepoUnfollowed, clitext.Params{clitext.ParamID: followID}), nil
	}), nil
}

func (v skillLibraryVerbs) repoCheck(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, err := v.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	lib := skillLibraryOf(v.store)
	follows, single, err := v.repoTargets(input, lib)
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(skillParamRepoYes)
	opts, err := v.repoOptions(actor, yes)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := v.lang()
	views := make([]repoReportView, 0, len(follows))
	texts := make([]string, 0, len(follows))
	for index := range follows {
		next, report, refreshErr := v.refreshRepo(ctx, lib, follows[index], opts)
		if refreshErr != nil {
			if single {
				return contracts.Result{}, v.repoFault(refreshErr, follows[index].ID)
			}
			texts = append(texts, v.repoFailureText(lang, follows[index], refreshErr))
			continue
		}
		view := repoReportOf(next.ID, report)
		views = append(views, view)
		texts = append(texts, v.repoReportText(lang, v.textIn(lang, clitext.HostSkillRepoChecked, clitext.Params{clitext.ParamID: next.ID, clitext.ParamCommit: report.Commit}), view))
	}
	return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
		if len(texts) == 0 {
			return v.textIn(lang, clitext.HostSkillRepoNone, nil), nil
		}
		return strings.Join(texts, "\n"), nil
	}), nil
}

func (v skillLibraryVerbs) repoTargets(input contracts.Input, lib *skilllibrary.Library) ([]skilllibrary.Follow, bool, error) {
	if strings.TrimSpace(cli.FirstOperand("", input.Rest)) == "" {
		follows, err := lib.Follows()
		if err != nil {
			return nil, false, skillLibraryError(v.messages, true, "", 0, err)
		}
		return follows, false, nil
	}
	followID, err := v.repoIDOf(input)
	if err != nil {
		return nil, true, err
	}
	follow, err := lib.Follow(followID)
	if err != nil {
		return nil, true, v.repoFault(err, followID)
	}
	return []skilllibrary.Follow{follow}, true, nil
}

func (v skillLibraryVerbs) refreshRepo(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, opts skillrepo.Options) (skilllibrary.Follow, skillrepo.Report, error) {
	var next skilllibrary.Follow
	var report skillrepo.Report
	err := v.withCheckout(ctx, follow.Origin, follow.Ref, follow.Path, func(checkout, commit string) error {
		synced, rep, syncErr := skillrepo.Sync(ctx, lib, follow, checkout, commit, opts)
		if syncErr != nil {
			return syncErr
		}
		next, report = synced, rep
		return nil
	})
	if err != nil {
		if saveErr := markRepoFailure(ctx, lib, follow, err); saveErr != nil {
			return follow, skillrepo.Report{}, saveErr
		}
		return follow, skillrepo.Report{}, err
	}
	next.Checked, next.Error = time.Now(), ""
	if saveErr := lib.SaveFollow(ctx, next); saveErr != nil {
		return follow, skillrepo.Report{}, saveErr
	}
	return next, report, nil
}

func (v skillLibraryVerbs) withCheckout(ctx context.Context, origin, ref, folder string, use func(checkout, commit string) error) (err error) {
	base := filepath.Join(filepath.Dir(statePathOf(v.store)), skillRepoWorkDir)
	if mkErr := os.MkdirAll(base, skillRepoDirMode); mkErr != nil {
		return skillStorageError(v.messages, "", mkErr)
	}
	work, err := os.MkdirTemp(base, skillRepoCheckoutPre)
	if err != nil {
		return skillStorageError(v.messages, "", err)
	}
	defer func() {
		if removeErr := os.RemoveAll(work); removeErr != nil && err == nil {
			err = skillStorageError(v.messages, "", removeErr)
		}
	}()
	checkout := filepath.Join(work, skillRepoCheckout)
	commit, err := skillrepo.Fetch(ctx, origin, ref, checkout)
	if err != nil {
		return v.repoFault(err, 0)
	}
	located, err := skillrepo.Locate(checkout, folder)
	if err != nil {
		return v.repoFault(err, 0)
	}
	return use(located, commit)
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

func (v skillLibraryVerbs) repoDuplicate(lib *skilllibrary.Library, candidate skilllibrary.Follow) error {
	held, err := lib.Follows()
	if err != nil {
		return skillLibraryError(v.messages, true, "", 0, err)
	}
	for index := range held {
		if held[index].Origin == candidate.Origin && held[index].Ref == candidate.Ref && held[index].Path == candidate.Path {
			return v.repoFault(skilllibrary.ErrDuplicateFollow, 0)
		}
	}
	return nil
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
	for _, mapping := range skillRepoFaultMappings() {
		if errors.Is(err, mapping.cause) {
			return skillFailure(v.messages, err, mapping.key, repoFaultParams(mapping.key, followID))
		}
	}
	return skillLibraryError(v.messages, true, "", 0, err)
}

func repoFaultParams(key clitext.Key, followID int) clitext.Params {
	if key == clitext.HostFaultSkillRepoUnknown {
		return clitext.Params{clitext.ParamID: followID}
	}
	return nil
}

func repoFaultKey(err error) clitext.Key {
	for _, mapping := range skillRepoFaultMappings() {
		if errors.Is(err, mapping.cause) {
			return mapping.key
		}
	}
	return clitext.HostFaultSkillStorage
}

func markRepoFailure(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, cause error) error {
	follow.Error, follow.Checked = string(repoFaultKey(cause)), time.Now()
	return lib.SaveFollow(ctx, follow)
}

func repoReportOf(followID int, report skillrepo.Report) repoReportView {
	view := repoReportView{
		ID:         followID,
		Commit:     report.Commit,
		Created:    report.Created,
		Announced:  report.Announced,
		Proposed:   report.Proposed,
		Unchanged:  report.Unchanged,
		Collisions: report.Collisions,
		Missing:    report.Missing,
	}
	for index := range report.Refused {
		view.Refused = append(view.Refused, report.Refused[index].Name)
	}
	return view
}

func repoFollowViewOf(follow skilllibrary.Follow) repoFollowView {
	return repoFollowView{ID: follow.ID, Origin: follow.Origin, Ref: follow.Ref, Path: follow.Path, Commit: follow.Commit, Error: follow.Error}
}

func (v skillLibraryVerbs) repoReportText(lang i18n.Language, header string, view repoReportView) string {
	lines := []string{header}
	parts := []struct {
		key   clitext.Key
		names []string
	}{
		{clitext.HostSkillRepoCreated, view.Created},
		{clitext.HostSkillRepoAnnounced, view.Announced},
		{clitext.HostSkillRepoProposed, view.Proposed},
		{clitext.HostSkillRepoUnchanged, view.Unchanged},
		{clitext.HostSkillRepoCollision, view.Collisions},
		{clitext.HostSkillRepoRefused, view.Refused},
		{clitext.HostSkillRepoMissing, view.Missing},
	}
	for index := range parts {
		if len(parts[index].names) > 0 {
			lines = append(lines, v.printedIn(lang, parts[index].key, clitext.Params{clitext.ParamNames: strings.Join(parts[index].names, ", ")}))
		}
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) repoFailureText(lang i18n.Language, follow skilllibrary.Follow, cause error) string {
	row := v.printedIn(lang, clitext.HostSkillRepoRow, clitext.Params{
		clitext.ParamID:     follow.ID,
		clitext.ParamOrigin: follow.Origin,
		clitext.ParamRef:    follow.Ref,
		clitext.ParamCommit: follow.Commit,
	})
	key := repoFaultKey(cause)
	return row + " " + v.textIn(lang, key, repoFaultParams(key, follow.ID))
}

func (v skillLibraryVerbs) repoListText(lang i18n.Language, views []repoFollowView) string {
	if len(views) == 0 {
		return v.textIn(lang, clitext.HostSkillRepoNone, nil)
	}
	lines := make([]string, 0, len(views))
	for index := range views {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillRepoRow, clitext.Params{
			clitext.ParamID:     views[index].ID,
			clitext.ParamOrigin: views[index].Origin,
			clitext.ParamRef:    views[index].Ref,
			clitext.ParamCommit: views[index].Commit,
		}))
	}
	return strings.Join(lines, "\n")
}
