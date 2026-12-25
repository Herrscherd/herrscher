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

var skillRepoFaults = []repoFaultMapping{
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
	origin := cli.FirstOperand("", input.Rest)
	ref := strings.TrimSpace(input.Get(skillParamRepoRef))
	folder := strings.TrimSpace(input.Get(skillParamRepoPath))
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	_, yes := input.Lookup(skillParamRepoYes)
	lib := skillLibraryOf(v.store)
	if err := v.repoDuplicate(lib, origin, ref, folder); err != nil {
		return contracts.Result{}, err
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, true, "", 0, err)
	}
	proposal := skilllibrary.Follow{Origin: origin, Ref: ref, Path: folder, Owner: owner, By: author}
	lang := v.lang()
	var result contracts.Result
	err = v.withCheckout(ctx, origin, ref, folder, func(checkout, commit string) error {
		if !yes {
			opts, err := v.repoOptions(actor, false)
			if err != nil {
				return err
			}
			_, report, err := skillrepo.Sync(ctx, lib, proposal, checkout, commit, opts)
			if err != nil {
				return err
			}
			view := repoReportOf(0, report)
			result = cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
				return v.repoReportText(lang, v.textIn(lang, clitext.HostSkillRepoDryRun, nil), view), nil
			})
			return nil
		}
		opts, err := v.repoOptions(actor, true)
		if err != nil {
			return err
		}
		added, err := lib.AddFollow(ctx, proposal)
		if err != nil {
			return err
		}
		next, report, err := skillrepo.Sync(ctx, lib, added, checkout, commit, opts)
		if err != nil {
			if saveErr := markRepoFailure(ctx, lib, added, err); saveErr != nil {
				return saveErr
			}
			return v.repoFault(err, added.ID)
		}
		next.Checked, next.Error = time.Now(), ""
		if err := lib.SaveFollow(ctx, next); err != nil {
			return err
		}
		view := repoReportOf(next.ID, report)
		result = cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
			return v.repoReportText(lang, v.textIn(lang, clitext.HostSkillRepoFollowed, clitext.Params{clitext.ParamID: next.ID, clitext.ParamCommit: commit}), view), nil
		})
		return nil
	})
	return result, err
}

func (v skillLibraryVerbs) repoList(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if !skillActorOf(ctx, v.store).IsLocal() {
		return contracts.Result{}, skillFailure(v.messages, nil, clitext.HostFaultSkillRepoLocal, nil)
	}
	follows, err := skillLibraryOf(v.store).Follows()
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, true, "", 0, err)
	}
	views := make([]repoFollowView, 0, len(follows))
	for _, follow := range follows {
		views = append(views, repoFollowViewOf(follow))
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
	id, err := v.repoIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := skillLibraryOf(v.store).RemoveFollow(ctx, id); err != nil {
		return contracts.Result{}, v.repoFault(err, id)
	}
	lang := v.lang()
	return cli.Rendered(repoFollowView{ID: id}, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.textIn(lang, clitext.HostSkillRepoUnfollowed, clitext.Params{clitext.ParamID: id}), nil
	}), nil
}

func (v skillLibraryVerbs) repoCheck(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, err := v.repoWriter(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	lib := skillLibraryOf(v.store)
	follows, single, err := v.repoTargets(ctx, input, lib)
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
	for _, follow := range follows {
		next, report, err := v.refreshRepo(ctx, lib, follow, opts)
		if err != nil {
			if single {
				return contracts.Result{}, v.repoFault(err, follow.ID)
			}
			texts = append(texts, v.repoFailureText(lang, follow, err))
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

func (v skillLibraryVerbs) repoTargets(ctx context.Context, input contracts.Input, lib *skilllibrary.Library) ([]skilllibrary.Follow, bool, error) {
	if strings.TrimSpace(cli.FirstOperand("", input.Rest)) == "" {
		follows, err := lib.Follows()
		if err != nil {
			return nil, false, skillLibraryError(v.messages, true, "", 0, err)
		}
		return follows, false, nil
	}
	id, err := v.repoIDOf(input)
	if err != nil {
		return nil, true, err
	}
	follow, err := lib.Follow(id)
	if err != nil {
		return nil, true, v.repoFault(err, id)
	}
	return []skilllibrary.Follow{follow}, true, nil
}

func (v skillLibraryVerbs) refreshRepo(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, opts skillrepo.Options) (skilllibrary.Follow, skillrepo.Report, error) {
	var next skilllibrary.Follow
	var report skillrepo.Report
	err := v.withCheckout(ctx, follow.Origin, follow.Ref, follow.Path, func(checkout, commit string) error {
		synced, rep, err := skillrepo.Sync(ctx, lib, follow, checkout, commit, opts)
		if err != nil {
			return err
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
	if err := lib.SaveFollow(ctx, next); err != nil {
		return follow, skillrepo.Report{}, err
	}
	return next, report, nil
}

func (v skillLibraryVerbs) withCheckout(ctx context.Context, origin, ref, folder string, use func(checkout, commit string) error) error {
	base := filepath.Join(filepath.Dir(statePathOf(v.store)), skillRepoWorkDir)
	if err := os.MkdirAll(base, skillRepoDirMode); err != nil {
		return skillStorageError(v.messages, "", err)
	}
	work, err := os.MkdirTemp(base, skillRepoCheckoutPre)
	if err != nil {
		return skillStorageError(v.messages, "", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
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

func (v skillLibraryVerbs) repoDuplicate(lib *skilllibrary.Library, origin, ref, folder string) error {
	held, err := lib.Follows()
	if err != nil {
		return skillLibraryError(v.messages, true, "", 0, err)
	}
	for _, follow := range held {
		if follow.Origin == origin && follow.Ref == ref && follow.Path == folder {
			return v.repoFault(skilllibrary.ErrDuplicateFollow, 0)
		}
	}
	return nil
}

func (v skillLibraryVerbs) repoIDOf(input contracts.Input) (int, error) {
	raw := cli.FirstOperand("", input.Rest)
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, skillFailure(v.messages, err, clitext.HostFaultSkillRepoID, nil)
	}
	return id, nil
}

func (v skillLibraryVerbs) repoFault(err error, id int) error {
	for _, mapping := range skillRepoFaults {
		if errors.Is(err, mapping.cause) {
			return skillFailure(v.messages, err, mapping.key, repoFaultParams(mapping.key, id))
		}
	}
	return skillLibraryError(v.messages, true, "", 0, err)
}

func repoFaultParams(key clitext.Key, id int) clitext.Params {
	if key == clitext.HostFaultSkillRepoUnknown {
		return clitext.Params{clitext.ParamID: id}
	}
	return nil
}

func repoFaultKey(err error) clitext.Key {
	for _, mapping := range skillRepoFaults {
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

func repoReportOf(id int, report skillrepo.Report) repoReportView {
	view := repoReportView{
		ID:         id,
		Commit:     report.Commit,
		Created:    report.Created,
		Announced:  report.Announced,
		Proposed:   report.Proposed,
		Unchanged:  report.Unchanged,
		Collisions: report.Collisions,
		Missing:    report.Missing,
	}
	for _, refusal := range report.Refused {
		view.Refused = append(view.Refused, refusal.Name)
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
	for _, part := range parts {
		if len(part.names) > 0 {
			lines = append(lines, v.printedIn(lang, part.key, clitext.Params{clitext.ParamNames: strings.Join(part.names, ", ")}))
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
	return row + " " + v.textIn(lang, repoFaultKey(cause), repoFaultParams(repoFaultKey(cause), follow.ID))
}

func (v skillLibraryVerbs) repoListText(lang i18n.Language, views []repoFollowView) string {
	if len(views) == 0 {
		return v.textIn(lang, clitext.HostSkillRepoNone, nil)
	}
	lines := make([]string, 0, len(views))
	for _, view := range views {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillRepoRow, clitext.Params{
			clitext.ParamID:     view.ID,
			clitext.ParamOrigin: view.Origin,
			clitext.ParamRef:    view.Ref,
			clitext.ParamCommit: view.Commit,
		}))
	}
	return strings.Join(lines, "\n")
}
