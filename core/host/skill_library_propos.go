package host

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

const (
	skillVerbPropose   = "propose"
	skillVerbProposals = "proposals"
	skillVerbProposal  = "proposal"
	skillVerbAccept    = "accept"
	skillVerbRefuse    = "refuse"
	skillParamReason   = "reason"
)

func skillProposalCommands(verbs skillLibraryVerbs, name func(string) contracts.Name) []contracts.Command {
	return []contracts.Command{
		contracts.Leaf(name(skillVerbPropose), contracts.EffectWrite, verbs.propose).Access(skillResource).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false),
		contracts.Leaf(name(skillVerbProposals), contracts.EffectRead, verbs.proposals).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbProposal), contracts.EffectRead, verbs.proposal).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbAccept), contracts.EffectWrite, verbs.accept).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamExpect, clitext.CmdParamSkillExpect, false),
		contracts.Leaf(name(skillVerbRefuse), contracts.EffectWrite, verbs.refuse).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamReason, clitext.CmdParamSkillReason, false),
	}
}

type proposalView struct {
	ID      int       `json:"id"`
	Base    int       `json:"base"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Note    string    `json:"note"`
	Origin  string    `json:"origin"`
	Status  string    `json:"status"`
	Decider string    `json:"decider,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Version int       `json:"version,omitempty"`
}

type proposalListRow struct {
	proposalView

	Skill string `json:"skill"`
}

type proposalDetailView struct {
	proposalView

	Skill   string         `json:"skill"`
	Current int            `json:"current"`
	Files   []fileDiffView `json:"files"`
}

type fileDiffView struct {
	File      string             `json:"file"`
	Lines     []proposalDiffLine `json:"lines"`
	Truncated bool               `json:"truncated"`
}

type proposalWriteView struct {
	Name     string        `json:"name"`
	ID       int           `json:"id"`
	Base     int           `json:"base"`
	Version  int           `json:"version,omitempty"`
	Findings []findingView `json:"findings"`
}

func proposalViewOf(prop skilllibrary.Proposal) proposalView {
	view := proposalView{
		ID:      prop.ID,
		Base:    prop.Base,
		Author:  prop.Author.Person(),
		At:      prop.At,
		Note:    prop.Note,
		Origin:  string(prop.Origin),
		Status:  string(prop.Status),
		Reason:  prop.Reason,
		Version: prop.Version,
	}
	if prop.Decider != nil {
		view.Decider = prop.Decider.Person()
	}
	return view
}

func skillVisiblePermit(store *state.State, actor authz.Actor) skilllibrary.Permit {
	return func(current skilllibrary.Skill) error {
		return skillVisibleTo(store, actor, current.Owner())
	}
}

func proposalOriginOf(ctx context.Context) skilllibrary.Origin {
	if authz.PrincipalFrom(ctx).Session != "" {
		return skilllibrary.OriginAgent
	}
	return skilllibrary.OriginPerson
}

func (v skillLibraryVerbs) visibleSkill(ctx context.Context, name string) (skilllibrary.Skill, error) {
	skill, err := skillLibraryOf(v.store).Get(name)
	if err != nil {
		return skilllibrary.Skill{}, v.failure(ctx, name, 0, err)
	}
	if err := skillVisibleTo(v.store, skillActorOf(ctx, v.store), skill.Owner()); err != nil {
		return skilllibrary.Skill{}, v.failure(ctx, name, 0, err)
	}
	return skill, nil
}

func (v skillLibraryVerbs) proposalIDOf(input contracts.Input) (int, error) {
	if len(input.Rest) < 2 || strings.TrimSpace(input.Rest[1]) == "" {
		return 0, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillProposalMissingID, nil)
	}
	raw := strings.TrimSpace(input.Rest[1])
	proposalID, err := strconv.Atoi(raw)
	if err != nil || proposalID < 1 {
		return 0, v.messages.Failure(i18n.English, err, clitext.HostFaultSkillProposalNumber, clitext.Params{clitext.ParamName: raw})
	}
	return proposalID, nil
}

func (v skillLibraryVerbs) proposalFailure(ctx context.Context, name string, proposalID int, err error) error {
	local := skillActorOf(ctx, v.store).IsLocal()
	switch {
	case errors.Is(err, skilllibrary.ErrUnknownProposal):
		return v.messages.Failure(i18n.English, err, clitext.HostFaultSkillProposalUnknown, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID})
	case errors.Is(err, skilllibrary.ErrProposalClosed):
		return v.messages.Failure(i18n.English, err, clitext.HostFaultSkillProposalClosed, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID})
	case errors.Is(err, skilllibrary.ErrTooManyProposals):
		return v.messages.Failure(i18n.English, err, clitext.HostFaultSkillProposalLimit, nil)
	}
	return skillLibraryError(v.messages, local, name, 0, err)
}

func (v skillLibraryVerbs) propose(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	content, release, err := skillContentOf(v.messages, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { obs.LogCleanup(release()) }()
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, 0, err)
	}
	prop, notices, err := skillLibraryOf(v.store).Propose(ctx, name, author, proposalOriginOf(ctx), content, input.Get(skillParamNote), skillVisiblePermit(v.store, actor))
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, 0, err)
	}
	view := proposalWriteView{Name: name, ID: prop.ID, Base: prop.Base, Findings: findingViews(notices)}
	return v.proposalWritten(v.lang(), clitext.HostSkillLibProposed, clitext.Params{clitext.ParamName: name, clitext.ParamID: prop.ID}, view), nil
}

func (v skillLibraryVerbs) proposals(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	lib := skillLibraryOf(v.store)
	var rows []proposalListRow
	var unreadable []string
	var err error
	if raw := strings.TrimSpace(cli.FirstOperand("", input.Rest)); raw != "" {
		rows, unreadable, err = v.proposalsOfSkill(ctx, lib, raw)
	} else {
		rows, unreadable, err = v.proposalsOfVisibleSkills(ctx, lib)
	}
	if err != nil {
		return contracts.Result{}, err
	}
	lang := v.lang()
	return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
		return v.proposalsText(lang, rows, unreadable), nil
	}), nil
}

func (v skillLibraryVerbs) proposalsOfSkill(ctx context.Context, lib *skilllibrary.Library, raw string) ([]proposalListRow, []string, error) {
	skill, err := v.visibleSkill(ctx, raw)
	if err != nil {
		return nil, nil, err
	}
	return v.openProposalsOf(ctx, lib, skill.Name())
}

func (v skillLibraryVerbs) proposalsOfVisibleSkills(ctx context.Context, lib *skilllibrary.Library) ([]proposalListRow, []string, error) {
	listing, err := lib.List()
	if err != nil && len(corruptSkillNames(err)) == 0 {
		return nil, nil, v.failure(ctx, "", 0, err)
	}
	actor := skillActorOf(ctx, v.store)
	var rows []proposalListRow
	var unreadable []string
	for _, skill := range listing {
		if skillVisibleTo(v.store, actor, skill.Owner()) != nil {
			continue
		}
		found, bad, err := v.openProposalsOf(ctx, lib, skill.Name())
		if err != nil {
			return nil, nil, err
		}
		rows, unreadable = append(rows, found...), append(unreadable, bad...)
	}
	return rows, unreadable, nil
}

func (v skillLibraryVerbs) openProposalsOf(ctx context.Context, lib *skilllibrary.Library, name string) ([]proposalListRow, []string, error) {
	found, err := lib.Proposals(name)
	bad := corruptSkillNames(err)
	if err != nil && len(bad) == 0 {
		return nil, nil, v.failure(ctx, name, 0, err)
	}
	var rows []proposalListRow
	for index := range found {
		if found[index].Status == skilllibrary.StatusOpen {
			rows = append(rows, proposalListRow{Skill: name, proposalView: proposalViewOf(found[index])})
		}
	}
	if !skillActorOf(ctx, v.store).IsLocal() {
		return rows, nil, nil
	}
	return rows, bad, nil
}

func (v skillLibraryVerbs) proposalsText(lang i18n.Language, rows []proposalListRow, unreadable []string) string {
	if len(rows) == 0 && len(unreadable) == 0 {
		return v.textIn(lang, clitext.HostSkillLibNoProposals, nil)
	}
	lines := make([]string, 0, len(rows)+len(unreadable))
	for index := range rows {
		row := &rows[index]
		lines = append(lines, v.textIn(lang, clitext.HostSkillLibProposalRow, clitext.Params{
			clitext.ParamName:    row.Skill,
			clitext.ParamID:      row.ID,
			clitext.ParamVersion: row.Base,
			clitext.ParamAuthor:  row.Author,
			clitext.ParamWhen:    row.At.Format(skillTimeLayout),
			clitext.ParamNote:    row.Note,
		}))
	}
	for _, name := range unreadable {
		lines = append(lines, v.textIn(lang, clitext.HostSkillLibProposalUnreadable, clitext.Params{clitext.ParamName: name}))
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) proposal(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	proposalID, err := v.proposalIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, err := v.visibleSkill(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	lib := skillLibraryOf(v.store)
	prop, err := lib.Proposal(name, proposalID)
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	files, err := proposalDiffsOf(lib, skill, proposalID)
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	view := proposalDetailView{Skill: name, Current: skill.Current().Number, Files: files, proposalView: proposalViewOf(prop)}
	lang := v.lang()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.proposalText(lang, view), nil
	}), nil
}

func (v skillLibraryVerbs) proposalText(lang i18n.Language, view proposalDetailView) string {
	lines := []string{v.textIn(lang, clitext.HostSkillLibProposalHeader, clitext.Params{
		clitext.ParamName:    view.Skill,
		clitext.ParamID:      view.ID,
		clitext.ParamAuthor:  view.Author,
		clitext.ParamWhen:    view.At.Format(skillTimeLayout),
		clitext.ParamVersion: view.Base,
		clitext.ParamCurrent: view.Current,
		clitext.ParamStatus:  view.Status,
	})}
	if view.Note != "" {
		lines = append(lines, v.textIn(lang, clitext.HostSkillLibProposalNote, clitext.Params{clitext.ParamNote: view.Note}))
	}
	for _, file := range view.Files {
		lines = append(lines, "", v.textIn(lang, clitext.HostSkillLibProposalFile, clitext.Params{clitext.ParamFile: file.File}))
		for _, line := range file.Lines {
			lines = append(lines, line.Op+" "+line.Text)
		}
		if file.Truncated {
			lines = append(lines, v.textIn(lang, clitext.HostSkillLibProposalTruncated, nil))
		}
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) accept(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	proposalID, err := v.proposalIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	accepter, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	expected := 0
	if raw := input.Get(skillParamExpect); raw != "" {
		if expected, err = parseSkillVersion(v.messages, raw); err != nil {
			return contracts.Result{}, err
		}
	}
	skill, notices, err := skillLibraryOf(v.store).Accept(ctx, name, proposalID, expected, accepter, skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	view := proposalWriteView{Name: name, ID: proposalID, Version: skill.Current().Number, Findings: findingViews(notices)}
	return v.proposalWritten(v.lang(), clitext.HostSkillLibAccepted, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamVersion: view.Version}, view), nil
}

func (v skillLibraryVerbs) refuse(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	proposalID, err := v.proposalIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	refuser, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	prop, err := skillLibraryOf(v.store).Refuse(ctx, name, proposalID, refuser, input.Get(skillParamReason), skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	view := proposalWriteView{Name: name, ID: prop.ID, Base: prop.Base, Findings: []findingView{}}
	return v.proposalWritten(v.lang(), clitext.HostSkillLibRefused, clitext.Params{clitext.ParamName: name, clitext.ParamID: prop.ID}, view), nil
}

func (v skillLibraryVerbs) proposalWritten(lang i18n.Language, key clitext.Key, params clitext.Params, view proposalWriteView) contracts.Result {
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		lines := []string{v.textIn(lang, key, params)}
		for _, finding := range view.Findings {
			lines = append(lines, v.textIn(lang, clitext.HostSkillLibFinding, clitext.Params{clitext.ParamKind: finding.Kind, clitext.ParamFile: finding.File, clitext.ParamLine: finding.Line}))
		}
		return strings.Join(lines, "\n"), nil
	})
}

func proposalDiffsOf(lib *skilllibrary.Library, skill skilllibrary.Skill, proposalID int) ([]fileDiffView, error) {
	current, err := lib.OpenVersion(skill.Name(), skill.Current().Number)
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(current.Close()) }()
	proposed, err := lib.OpenProposal(skill.Name(), proposalID)
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(proposed.Close()) }()
	before, err := fileTextsOf(current.FS())
	if err != nil {
		return nil, err
	}
	after, err := fileTextsOf(proposed.FS())
	if err != nil {
		return nil, err
	}
	var files []fileDiffView
	for _, file := range sortedUnion(before, after) {
		if before[file] == after[file] {
			continue
		}
		lines, truncated := proposalLineDiff(before[file], after[file])
		files = append(files, fileDiffView{File: file, Lines: lines, Truncated: truncated})
	}
	return files, nil
}

func fileTextsOf(fsys fs.FS) (map[string]string, error) {
	texts := make(map[string]string)
	err := fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		payload, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		texts[file] = string(payload)
		return nil
	})
	return texts, err
}

func sortedUnion(first, second map[string]string) []string {
	var names []string
	for name := range first {
		names = append(names, name)
	}
	for name := range second {
		if _, seen := first[name]; !seen {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
