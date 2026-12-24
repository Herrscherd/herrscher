package host

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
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
	skillParamFile     = "file"
)

func skillProposalCommands(verbs skillLibraryVerbs, name func(string) contracts.Name) []contracts.Command {
	return []contracts.Command{
		contracts.Leaf(name(skillVerbPropose), contracts.EffectWrite, verbs.propose).Access(skillResource).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false),
		contracts.Leaf(name(skillVerbProposals), contracts.EffectRead, verbs.proposals).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbProposal), contracts.EffectRead, verbs.proposal).Access(skillResource).Sessions(contracts.SessionReads).
			ValueParam(skillParamFile, clitext.CmdParamSkillFile, false),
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

type proposalFault struct {
	Name  string `json:"skill"`
	ID    int    `json:"id,omitempty"`
	Cause error  `json:"-"`
}

type proposalListView struct {
	Proposals  []proposalListRow `json:"proposals"`
	Unreadable []proposalFault   `json:"unreadable"`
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

type proposalFileView struct {
	Skill  string `json:"skill"`
	ID     int    `json:"id"`
	File   string `json:"file"`
	Binary bool   `json:"binary"`
	Bytes  int    `json:"bytes"`
	Text   string `json:"text,omitempty"`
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
		return 0, skillFailure(v.messages, nil, clitext.HostFaultSkillProposalMissingID, nil)
	}
	raw := strings.TrimSpace(input.Rest[1])
	proposalID, err := strconv.Atoi(raw)
	if err != nil || proposalID < 1 {
		return 0, skillFailure(v.messages, err, clitext.HostFaultSkillProposalNumber, clitext.Params{clitext.ParamName: raw})
	}
	return proposalID, nil
}

func (v skillLibraryVerbs) proposalFailure(ctx context.Context, name string, proposalID int, err error) error {
	local := skillActorOf(ctx, v.store).IsLocal()
	var partial *skilllibrary.PartialAcceptanceError
	switch {
	case errors.Is(err, skilllibrary.ErrUnknownProposal):
		return skillFailure(v.messages, err, clitext.HostFaultSkillProposalUnknown, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID})
	case errors.Is(err, skilllibrary.ErrProposalClosed):
		return skillFailure(v.messages, err, clitext.HostFaultSkillProposalClosed, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID})
	case errors.Is(err, skilllibrary.ErrTooManyProposals):
		return skillFailure(v.messages, err, clitext.HostFaultSkillProposalLimit, nil)
	case errors.As(err, &partial):
		slog.Error("skill acceptance left the proposal open", "skill", name, "proposal", proposalID, "version", partial.Version, "cause", partial.Err)
		return skillFailure(v.messages, err, clitext.HostFaultSkillAcceptedOpen, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamVersion: partial.Version})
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
	content, release, err := skillContentOf(ctx, v.messages, actor, input)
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
	var listing proposalListView
	if raw := strings.TrimSpace(cli.FirstOperand("", input.Rest)); raw != "" {
		skill, err := v.visibleSkill(ctx, raw)
		if err != nil {
			return contracts.Result{}, err
		}
		listing = v.openProposalsOf(lib, skill.Name())
	} else {
		var err error
		if listing, err = v.proposalsOfVisibleSkills(ctx, lib); err != nil {
			return contracts.Result{}, err
		}
	}
	if !skillActorOf(ctx, v.store).IsLocal() {
		logProposalFaults(listing.Unreadable)
		listing.Unreadable = nil
	}
	lang := v.lang()
	return cli.Rendered(listing, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.proposalsText(lang, listing), nil
	}), nil
}

func (v skillLibraryVerbs) proposalsOfVisibleSkills(ctx context.Context, lib *skilllibrary.Library) (proposalListView, error) {
	listing, listErr := lib.List()
	unreadable := corruptSkillNames(listErr)
	if listErr != nil && len(unreadable) == 0 {
		return proposalListView{}, skillStorageError(v.messages, "", listErr)
	}
	if listErr != nil {
		slog.Warn("skill proposals: the library listing is incomplete", "err", listErr)
	}
	var view proposalListView
	for _, name := range unreadable {
		view.Unreadable = append(view.Unreadable, proposalFault{Name: name, Cause: listErr})
	}
	actor := skillActorOf(ctx, v.store)
	for _, skill := range listing {
		visible := skillVisibleTo(v.store, actor, skill.Owner()) == nil
		if !visible && !actor.IsLocal() {
			continue
		}
		found := v.openProposalsOf(lib, skill.Name())
		if !visible {
			found.Proposals = nil
		}
		view.merge(found)
	}
	return view, nil
}

func (v skillLibraryVerbs) openProposalsOf(lib *skilllibrary.Library, name string) proposalListView {
	found, err := lib.Proposals(name)
	view := proposalListView{Unreadable: proposalFaultsOf(name, err)}
	for index := range found {
		if found[index].Status == skilllibrary.StatusOpen {
			view.Proposals = append(view.Proposals, proposalListRow{Skill: name, proposalView: proposalViewOf(found[index])})
		}
	}
	return view
}

func (v *proposalListView) merge(other proposalListView) {
	v.Proposals = append(v.Proposals, other.Proposals...)
	v.Unreadable = append(v.Unreadable, other.Unreadable...)
}

func proposalFaultsOf(name string, err error) []proposalFault {
	var faults []proposalFault
	for _, cause := range joinedCauses(err) {
		var unreadable *skilllibrary.UnreadableProposalError
		switch {
		case errors.As(cause, &unreadable):
			faults = append(faults, proposalFault{Name: name, ID: unreadable.ID, Cause: unreadable.Err})
		case errors.Is(cause, skilllibrary.ErrUnknownSkill):
		default:
			faults = append(faults, proposalFault{Name: name, Cause: cause})
		}
	}
	return faults
}

func joinedCauses(err error) []error {
	if err == nil {
		return nil
	}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return joined.Unwrap()
	}
	return []error{err}
}

func logProposalFaults(faults []proposalFault) {
	for _, fault := range faults {
		slog.Warn("skill proposal unreadable", "skill", fault.Name, "proposal", fault.ID, "cause", fault.Cause)
	}
}

func (v skillLibraryVerbs) proposalsText(lang i18n.Language, listing proposalListView) string {
	if len(listing.Proposals) == 0 && len(listing.Unreadable) == 0 {
		return v.printedIn(lang, clitext.HostSkillLibNoProposals, nil)
	}
	lines := make([]string, 0, len(listing.Proposals)+len(listing.Unreadable))
	for index := range listing.Proposals {
		row := &listing.Proposals[index]
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibProposalRow, clitext.Params{
			clitext.ParamName:    row.Skill,
			clitext.ParamID:      row.ID,
			clitext.ParamVersion: row.Base,
			clitext.ParamAuthor:  row.Author,
			clitext.ParamWhen:    row.At.Format(skillTimeLayout),
			clitext.ParamNote:    row.Note,
		}))
	}
	for _, fault := range listing.Unreadable {
		lines = append(lines, v.unreadableText(lang, fault))
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) unreadableText(lang i18n.Language, fault proposalFault) string {
	if fault.ID == 0 {
		return v.printedIn(lang, clitext.HostSkillLibSkillUnreadable, clitext.Params{clitext.ParamName: fault.Name})
	}
	return v.printedIn(lang, clitext.HostSkillLibProposalUnreadable, clitext.Params{clitext.ParamName: fault.Name, clitext.ParamID: fault.ID})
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
	if file := input.Get(skillParamFile); file != "" {
		return v.proposalFile(ctx, lib, name, proposalID, file)
	}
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

func (v skillLibraryVerbs) proposalFile(ctx context.Context, lib *skilllibrary.Library, name string, proposalID int, file string) (contracts.Result, error) {
	view, err := proposalFileOf(lib, name, proposalID, file)
	if errors.Is(err, errNoProposalFile) {
		return contracts.Result{}, skillFailure(v.messages, err, clitext.HostFaultSkillProposalFile, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamFile: file})
	}
	if err != nil {
		return contracts.Result{}, v.proposalFailure(ctx, name, proposalID, err)
	}
	lang := v.lang()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		if view.Binary {
			return v.printedIn(lang, clitext.HostSkillLibFileBinaryOnly, clitext.Params{clitext.ParamFile: view.File, clitext.ParamBytes: view.Bytes}), nil
		}
		return skillPrinted(view.Text), nil
	}), nil
}

var errNoProposalFile = errors.New("no-proposal-file")

func proposalFileOf(lib *skilllibrary.Library, name string, proposalID int, file string) (proposalFileView, error) {
	if !fs.ValidPath(file) || file == "." {
		return proposalFileView{}, errNoProposalFile
	}
	content, err := lib.OpenProposal(name, proposalID)
	if err != nil {
		return proposalFileView{}, err
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	payload, err := fs.ReadFile(content.FS(), file)
	if errors.Is(err, fs.ErrNotExist) {
		return proposalFileView{}, errNoProposalFile
	}
	if err != nil {
		return proposalFileView{}, err
	}
	snapshot := newFileSnapshot(payload, false)
	view := proposalFileView{Skill: name, ID: proposalID, File: file, Binary: snapshot.binary, Bytes: snapshot.size}
	if !snapshot.binary {
		view.Text = snapshot.text
	}
	return view, nil
}

func (v skillLibraryVerbs) proposalText(lang i18n.Language, view proposalDetailView) string {
	lines := []string{v.printedIn(lang, clitext.HostSkillLibProposalHeader, clitext.Params{
		clitext.ParamName:    view.Skill,
		clitext.ParamID:      view.ID,
		clitext.ParamAuthor:  view.Author,
		clitext.ParamWhen:    view.At.Format(skillTimeLayout),
		clitext.ParamVersion: view.Base,
		clitext.ParamCurrent: view.Current,
		clitext.ParamStatus:  view.Status,
	})}
	if view.Note != "" {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibProposalNote, clitext.Params{clitext.ParamNote: view.Note}))
	}
	if view.Decider != "" {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibProposalDecision, clitext.Params{clitext.ParamStatus: view.Status, clitext.ParamAuthor: view.Decider}))
	}
	if view.Reason != "" {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibProposalReason, clitext.Params{clitext.ParamReason: view.Reason}))
	}
	for _, file := range view.Files {
		lines = append(lines, "")
		lines = append(lines, v.fileDiffLines(lang, file)...)
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) fileDiffLines(lang i18n.Language, file fileDiffView) []string {
	lines := []string{v.printedIn(lang, fileStateKey(file.State), clitext.Params{clitext.ParamFile: file.File})}
	if file.Binary {
		return append(lines, v.printedIn(lang, clitext.HostSkillLibFileBinary, clitext.Params{clitext.ParamFile: file.File, clitext.ParamBefore: file.BeforeSize, clitext.ParamAfter: file.AfterSize}))
	}
	if file.BeforeExec != file.AfterExec {
		lines = append(lines, v.printedIn(lang, execKey(file.AfterExec), clitext.Params{clitext.ParamFile: file.File}))
	}
	for _, line := range file.Lines {
		lines = append(lines, v.diffLineText(lang, line))
	}
	if file.Truncated {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibProposalTruncated, nil))
	}
	return lines
}

func (v skillLibraryVerbs) diffLineText(lang i18n.Language, line proposalDiffLine) string {
	if line.Op == diffCut {
		return v.printedIn(lang, clitext.HostSkillLibProposalCut, nil)
	}
	return line.Op + " " + skillPrinted(line.Text)
}

func fileStateKey(status string) clitext.Key {
	switch status {
	case stateAdded:
		return clitext.HostSkillLibFileAdded
	case stateRemoved:
		return clitext.HostSkillLibFileRemoved
	}
	return clitext.HostSkillLibFileModified
}

func execKey(executable bool) clitext.Key {
	if executable {
		return clitext.HostSkillLibFileExecOn
	}
	return clitext.HostSkillLibFileExecOff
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
		lines := []string{v.printedIn(lang, key, params)}
		for _, finding := range view.Findings {
			lines = append(lines, v.printedIn(lang, clitext.HostSkillLibFinding, clitext.Params{clitext.ParamKind: finding.Kind, clitext.ParamFile: finding.File, clitext.ParamLine: finding.Line}))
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
	before, err := fileSnapshotsOf(current.FS())
	if err != nil {
		return nil, err
	}
	after, err := fileSnapshotsOf(proposed.FS())
	if err != nil {
		return nil, err
	}
	var files []fileDiffView
	for _, file := range sortedUnion(before, after) {
		beforeFile, inBefore := before[file]
		afterFile, inAfter := after[file]
		if view, changed := fileDiffOf(file, beforeFile, afterFile, inBefore, inAfter); changed {
			files = append(files, view)
		}
	}
	return files, nil
}

func sortedUnion[T any](first, second map[string]T) []string {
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
