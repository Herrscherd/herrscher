package host

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	skillVerbShow     = "show"
	skillVerbVersions = "versions"
	skillVerbCreate   = "create"
	skillVerbEdit     = "edit"
	skillVerbRevert   = "revert"
	skillVerbShare    = "share"
	skillVerbImport   = "import"
	skillVerbPromote  = "promote"
)

type skillLibraryVerbs struct {
	messages *clitext.Messages
	lang     languageSource
	store    *state.State
}

func skillLibraryCommands(messages *clitext.Messages, lang languageSource, store *state.State) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	verbs := skillLibraryVerbs{messages: messages, lang: lang, store: store}
	commands := []contracts.Command{
		contracts.Leaf(name(skillVerbShow), contracts.EffectRead, verbs.show).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbVersions), contracts.EffectRead, verbs.versions).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbCreate), contracts.EffectWrite, verbs.create).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false),
		contracts.Leaf(name(skillVerbEdit), contracts.EffectWrite, verbs.edit).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false).
			ValueParam(skillParamExpect, clitext.CmdParamSkillExpect, false),
		contracts.Leaf(name(skillVerbRevert), contracts.EffectWrite, verbs.revert).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamTo, clitext.CmdParamSkillTo, true).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false),
		contracts.Leaf(name(skillVerbShare), contracts.EffectWrite, verbs.share).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, true),
		contracts.Leaf(name(skillVerbImport), contracts.EffectWrite, verbs.importSkill).Role(contracts.RoleOwner).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false),
		contracts.Leaf(name(skillVerbPromote), contracts.EffectWrite, verbs.promote).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamAs, clitext.CmdParamSkillAs, false),
	}
	commands = append(commands, skillProposalCommands(verbs, name)...)
	commands = append(commands, skillRepoCommands(verbs, name)...)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

func (v skillLibraryVerbs) textIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return v.messages.For(lang).Text(key, params)
}

func (v skillLibraryVerbs) printedIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return v.textIn(lang, key, clitext.Printable(params))
}

func skillPrinted(text string) string {
	return termpaint.EscapeLines(text).String()
}

type skillView struct {
	Name        string    `json:"name"`
	Owner       string    `json:"owner"`
	Source      string    `json:"source"`
	Version     int       `json:"version"`
	Author      string    `json:"author"`
	At          time.Time `json:"at"`
	Digest      string    `json:"digest"`
	Description string    `json:"description"`
	Files       []string  `json:"files"`
	Body        string    `json:"body"`
}

type versionView struct {
	Number int       `json:"number"`
	At     time.Time `json:"at"`
	Digest string    `json:"digest"`
	Author string    `json:"author"`
	Note   string    `json:"note"`
	Origin int       `json:"origin,omitempty"`
}

type findingView struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type skillWriteView struct {
	Name     string        `json:"name"`
	Owner    string        `json:"owner"`
	Version  int           `json:"version"`
	Findings []findingView `json:"findings"`
}

func (v skillLibraryVerbs) show(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, content, err := v.openVisible(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	view, err := v.skillViewOf(skill, content.FS())
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	lang := v.lang()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.showText(lang, view), nil
	}), nil
}

func (v skillLibraryVerbs) openVisible(ctx context.Context, name string) (skilllibrary.Skill, *skilllibrary.Content, error) {
	lib := skillLibraryOf(v.store)
	skill, err := lib.Get(name)
	if err != nil {
		return skilllibrary.Skill{}, nil, v.failure(ctx, name, 0, err)
	}
	if err = skillVisibleTo(v.store, skillActorOf(ctx, v.store), skill.Owner()); err != nil {
		return skilllibrary.Skill{}, nil, v.failure(ctx, name, 0, err)
	}
	content, err := lib.OpenVersion(name, skill.Current().Number)
	if err != nil {
		return skilllibrary.Skill{}, nil, v.failure(ctx, name, 0, err)
	}
	return skill, content, nil
}

func (v skillLibraryVerbs) skillViewOf(skill skilllibrary.Skill, fsys fs.FS) (skillView, error) {
	current := skill.Current()
	body, err := fs.ReadFile(fsys, skillMarkdownFile)
	if err != nil {
		return skillView{}, err
	}
	return skillView{
		Name:        skill.Name(),
		Owner:       skillOwnerLabel(v.store, skill.Owner()),
		Source:      skillSourceLabel(skill.Source()),
		Version:     current.Number,
		Author:      current.Author.Person(),
		At:          current.At,
		Digest:      current.Digest,
		Description: skills.Describe(fsys),
		Files:       cli.Rows(otherSkillFiles(fsys)),
		Body:        string(body),
	}, nil
}

func (v skillLibraryVerbs) showText(lang i18n.Language, view skillView) string {
	lines := []string{v.printedIn(lang, clitext.HostSkillLibHeader, clitext.Params{
		clitext.ParamName:    view.Name,
		clitext.ParamOwner:   view.Owner,
		clitext.ParamSource:  view.Source,
		clitext.ParamVersion: view.Version,
		clitext.ParamAuthor:  view.Author,
		clitext.ParamWhen:    view.At.Format(skillTimeLayout),
	})}
	if view.Description != "" {
		lines = append(lines, v.textIn(lang, clitext.HostSkillLibDescription, clitext.Params{clitext.ParamDescription: skillPrinted(view.Description)}))
	}
	if len(view.Files) > 0 {
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibFiles, clitext.Params{clitext.ParamFiles: strings.Join(view.Files, ", ")}))
	}
	if view.Body != "" {
		lines = append(lines, "", skillPrinted(view.Body))
	}
	return strings.Join(lines, "\n")
}

func otherSkillFiles(fsys fs.FS) []string {
	var others []string
	obs.LogCleanup(fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && file != skillMarkdownFile {
			others = append(others, path.Clean(file))
		}
		return err
	}))
	slices.Sort(others)
	return others
}

func (v skillLibraryVerbs) versions(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, err := skillLibraryOf(v.store).Get(name)
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	if err = skillVisibleTo(v.store, skillActorOf(ctx, v.store), skill.Owner()); err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	history := skill.Versions()
	views := make([]versionView, 0, len(history))
	for _, version := range slices.Backward(history) {
		views = append(views, versionView{
			Number: version.Number,
			At:     version.At,
			Digest: version.Digest,
			Author: version.Author.Person(),
			Note:   version.Note,
			Origin: version.Origin,
		})
	}
	lang := v.lang()
	return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
		return v.versionsText(lang, views), nil
	}), nil
}

func (v skillLibraryVerbs) versionsText(lang i18n.Language, views []versionView) string {
	if len(views) == 0 {
		return v.printedIn(lang, clitext.HostSkillLibNoVersions, nil)
	}
	lines := make([]string, 0, len(views))
	for _, view := range views {
		note := view.Note
		if note == "" && view.Origin > 0 {
			note = v.printedIn(lang, clitext.HostSkillLibCopyOf, clitext.Params{clitext.ParamFrom: view.Origin})
		}
		lines = append(lines, v.printedIn(lang, clitext.HostSkillLibVersionRow, clitext.Params{
			clitext.ParamVersion: view.Number,
			clitext.ParamWhen:    view.At.Format(skillTimeLayout),
			clitext.ParamAuthor:  view.Author,
			clitext.ParamNote:    note,
		}))
	}
	return strings.Join(lines, "\n")
}

func (v skillLibraryVerbs) create(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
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
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	created, notices, err := skillLibraryOf(v.store).Create(ctx, spec, author, content, input.Get(skillParamNote), skillCreatePermit(v.store, actor))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	view := skillWriteView{Name: name, Owner: skillOwnerLabel(v.store, created.Owner()), Version: created.Current().Number, Findings: findingViews(notices)}
	return v.written(v.lang(), clitext.HostSkillLibCreated, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: view.Version}, view), nil
}

func (v skillLibraryVerbs) edit(ctx context.Context, input contracts.Input) (contracts.Result, error) {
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
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	lib := skillLibraryOf(v.store)
	expected, err := v.expectedVersion(ctx, lib, name, input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, notices, err := lib.AddVersion(ctx, name, expected, author, content, input.Get(skillParamNote), skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	view := v.writeView(skill, notices)
	return v.written(v.lang(), clitext.HostSkillLibEdited, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: view.Version}, view), nil
}

func (v skillLibraryVerbs) expectedVersion(ctx context.Context, lib *skilllibrary.Library, name string, input contracts.Input) (int, error) {
	if raw := input.Get(skillParamExpect); raw != "" {
		return parseSkillVersion(v.messages, raw)
	}
	skill, err := lib.Get(name)
	if err != nil {
		return 0, v.failure(ctx, name, 0, err)
	}
	return skill.Current().Number, nil
}

func (v skillLibraryVerbs) revert(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	raw := input.Get(skillParamTo)
	if strings.TrimSpace(raw) == "" {
		return contracts.Result{}, skillFailure(v.messages, nil, clitext.HostFaultSkillToMissing, nil)
	}
	target, err := parseSkillVersion(v.messages, raw)
	if err != nil {
		return contracts.Result{}, err
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, target, err)
	}
	lib := skillLibraryOf(v.store)
	expected, err := v.expectedVersion(ctx, lib, name, contracts.Input{})
	if err != nil {
		return contracts.Result{}, err
	}
	skill, notices, err := lib.Revert(ctx, name, target, expected, author, input.Get(skillParamNote), skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, target, err)
	}
	view := v.writeView(skill, notices)
	return v.written(v.lang(), clitext.HostSkillLibReverted, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: view.Version, clitext.ParamFrom: target}, view), nil
}

func (v skillLibraryVerbs) share(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := skillNameOf(v.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	shared, err := skillLibraryOf(v.store).ChangeOwner(ctx, name, owner, skillPermit(v.store, actor, &owner))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	view := skillWriteView{Name: name, Owner: skillOwnerLabel(v.store, shared.Owner()), Version: shared.Current().Number, Findings: []findingView{}}
	return v.written(v.lang(), clitext.HostSkillLibShared, clitext.Params{clitext.ParamName: name, clitext.ParamOwner: view.Owner}, view), nil
}

func (v skillLibraryVerbs) writeView(skill skilllibrary.Skill, notices []skills.Finding) skillWriteView {
	return skillWriteView{Name: skill.Name(), Owner: skillOwnerLabel(v.store, skill.Owner()), Version: skill.Current().Number, Findings: findingViews(notices)}
}

func (v skillLibraryVerbs) written(lang i18n.Language, key clitext.Key, params clitext.Params, view skillWriteView) contracts.Result {
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		lines := []string{v.printedIn(lang, key, params)}
		for _, finding := range view.Findings {
			lines = append(lines, v.printedIn(lang, clitext.HostSkillLibFinding, clitext.Params{clitext.ParamKind: finding.Kind, clitext.ParamFile: finding.File, clitext.ParamLine: finding.Line}))
		}
		return strings.Join(lines, "\n"), nil
	})
}

func findingViews(notices []skills.Finding) []findingView {
	views := make([]findingView, 0, len(notices))
	for _, notice := range notices {
		views = append(views, findingView{Kind: notice.Kind.String(), File: notice.File, Line: notice.Line})
	}
	return views
}
