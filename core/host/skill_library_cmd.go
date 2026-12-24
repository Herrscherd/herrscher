package host

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	skillVerbShow     = "show"
	skillVerbVersions = "versions"
	skillVerbCreate   = "create"
	skillVerbEdit     = "edit"
	skillVerbRevert   = "revert"
	skillVerbShare    = "share"
)

type skillLibraryVerbs struct {
	messages    *hostMessages
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
}

func skillLibraryCommands(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	verbs := skillLibraryVerbs{messages: messages, cliMessages: cliMessages, lang: lang, store: store}
	commands := []contracts.Command{
		contracts.Leaf(name(skillVerbShow), contracts.EffectRead, verbs.show).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbVersions), contracts.EffectRead, verbs.versions).Access(skillResource).Sessions(contracts.SessionReads),
		contracts.Leaf(name(skillVerbCreate), contracts.EffectWrite, verbs.create).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, false).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false),
		contracts.Leaf(name(skillVerbEdit), contracts.EffectWrite, verbs.edit).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false).
			ValueParam(skillParamBody, clitext.CmdParamSkillBody, false).
			ValueParam(skillParamFrom, clitext.CmdParamSkillFrom, false).
			ValueParam(skillParamExpect, clitext.CmdParamSkillExpect, false),
		contracts.Leaf(name(skillVerbRevert), contracts.EffectWrite, verbs.revert).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).
			ValueParam(skillParamTo, clitext.CmdParamSkillTo, true).
			ValueParam(skillParamNote, clitext.CmdParamSkillNote, false),
		contracts.Leaf(name(skillVerbShare), contracts.EffectWrite, verbs.share).Role(contracts.RoleMember).Access(skillResource).Sessions(contracts.SessionNever).
			ValueParam(skillParamOwner, clitext.CmdParamSkillOwner, true),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

func (v skillLibraryVerbs) text(key clitext.Key, params clitext.Params) string {
	return replyText(v.cliMessages, v.lang()).Text(key, params)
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
	defer func() { logCleanup(content.Close()) }()
	return cli.Data(v.describe(skill, content.FS()), nil)
}

func (v skillLibraryVerbs) openVisible(ctx context.Context, name string) (skilllibrary.Skill, *skilllibrary.Content, error) {
	lib := skillLibraryOf(v.store)
	skill, err := lib.Get(name)
	if err != nil {
		return skilllibrary.Skill{}, nil, skillLibraryError(v.messages, name, 0, err)
	}
	if err = skillVisibleTo(v.store, skillActorOf(ctx, v.store), skill.Owner()); err != nil {
		return skilllibrary.Skill{}, nil, skillLibraryError(v.messages, name, 0, err)
	}
	content, err := lib.OpenVersion(name, skill.Current().Number)
	if err != nil {
		return skilllibrary.Skill{}, nil, skillLibraryError(v.messages, name, 0, err)
	}
	return skill, content, nil
}

func (v skillLibraryVerbs) describe(skill skilllibrary.Skill, fsys fs.FS) string {
	current := skill.Current()
	lines := []string{v.text(clitext.HostSkillLibHeader, clitext.Params{
		clitext.ParamName:    skill.Name(),
		clitext.ParamOwner:   skillOwnerLabel(v.store, skill.Owner()),
		clitext.ParamSource:  skillSourceLabel(skill.Source()),
		clitext.ParamVersion: current.Number,
		clitext.ParamAuthor:  current.Author.Person(),
		clitext.ParamWhen:    current.At.Format(skillTimeLayout),
	})}
	if description := skills.Describe(fsys); description != "" {
		lines = append(lines, v.text(clitext.HostSkillLibDescription, clitext.Params{clitext.ParamDescription: description}))
	}
	if others := otherSkillFiles(fsys); len(others) > 0 {
		lines = append(lines, v.text(clitext.HostSkillLibFiles, clitext.Params{clitext.ParamFiles: strings.Join(others, ", ")}))
	}
	if body, err := fs.ReadFile(fsys, skillMarkdownFile); err == nil {
		lines = append(lines, "", string(body))
	}
	return strings.Join(lines, "\n")
}

func otherSkillFiles(fsys fs.FS) []string {
	var others []string
	logCleanup(fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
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
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	if err = skillVisibleTo(v.store, skillActorOf(ctx, v.store), skill.Owner()); err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	history := skill.Versions()
	if len(history) == 0 {
		return cli.Data(v.text(clitext.HostSkillLibNoVersions, nil), nil)
	}
	lines := make([]string, 0, len(history))
	for _, version := range slices.Backward(history) {
		lines = append(lines, v.text(clitext.HostSkillLibVersionRow, clitext.Params{
			clitext.ParamVersion: version.Number,
			clitext.ParamWhen:    version.At.Format(skillTimeLayout),
			clitext.ParamAuthor:  version.Author.Person(),
			clitext.ParamNote:    v.noteOf(version),
		}))
	}
	return cli.Data(strings.Join(lines, "\n"), nil)
}

func (v skillLibraryVerbs) noteOf(version skilllibrary.Version) string {
	if version.Note == "" && version.Origin > 0 {
		return v.text(clitext.HostSkillLibCopyOf, clitext.Params{clitext.ParamFrom: version.Origin})
	}
	return version.Note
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
	if err = skillWritableBy(v.store, actor, owner); err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	content, release, err := skillContentOf(v.messages, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { logCleanup(release()) }()
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	created, notices, err := skillLibraryOf(v.store).Create(ctx, spec, author, content, input.Get(skillParamNote))
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	return cli.Data(v.withNotices(v.text(clitext.HostSkillLibCreated, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: created.Current().Number}), notices), nil)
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
	content, release, err := skillContentOf(v.messages, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { logCleanup(release()) }()
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	lib := skillLibraryOf(v.store)
	expected, err := v.expectedVersion(lib, name, input)
	if err != nil {
		return contracts.Result{}, err
	}
	version, notices, err := lib.AddVersion(ctx, name, expected, author, content, input.Get(skillParamNote), skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	return cli.Data(v.withNotices(v.text(clitext.HostSkillLibEdited, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: version.Number}), notices), nil)
}

func (v skillLibraryVerbs) expectedVersion(lib *skilllibrary.Library, name string, input contracts.Input) (int, error) {
	if raw := input.Get(skillParamExpect); raw != "" {
		return parseSkillVersion(v.messages, raw)
	}
	skill, err := lib.Get(name)
	if err != nil {
		return 0, skillLibraryError(v.messages, name, 0, err)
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
		return contracts.Result{}, wrapHost(v.messages, nil, msgSkillLibToMissing, nil)
	}
	target, err := parseSkillVersion(v.messages, raw)
	if err != nil {
		return contracts.Result{}, err
	}
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, target, err)
	}
	lib := skillLibraryOf(v.store)
	expected, err := v.expectedVersion(lib, name, contracts.Input{})
	if err != nil {
		return contracts.Result{}, err
	}
	version, notices, err := lib.Revert(ctx, name, target, expected, author, input.Get(skillParamNote), skillPermit(v.store, actor, nil))
	if err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, target, err)
	}
	return cli.Data(v.withNotices(v.text(clitext.HostSkillLibReverted, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: version.Number, clitext.ParamFrom: target}), notices), nil)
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
	if _, err := skillLibraryOf(v.store).ChangeOwner(ctx, name, owner, skillPermit(v.store, actor, &owner)); err != nil {
		return contracts.Result{}, skillLibraryError(v.messages, name, 0, err)
	}
	return cli.Data(v.text(clitext.HostSkillLibShared, clitext.Params{clitext.ParamName: name, clitext.ParamOwner: skillOwnerLabel(v.store, owner)}), nil)
}

func (v skillLibraryVerbs) withNotices(reply string, notices []skills.Finding) string {
	lines := []string{reply}
	for _, notice := range notices {
		lines = append(lines, v.text(clitext.HostSkillLibFinding, clitext.Params{clitext.ParamKind: notice.Kind.String(), clitext.ParamFile: notice.File, clitext.ParamLine: notice.Line}))
	}
	return strings.Join(lines, "\n")
}
