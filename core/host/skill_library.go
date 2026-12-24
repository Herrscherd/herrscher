package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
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
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	skillResource         = contracts.Resource(skillFamily)
	skillLibraryDir       = "skill-library"
	skillMarkdownFile     = "SKILL.md"
	skillParamBody        = "body"
	skillParamFrom        = "from"
	skillParamOwner       = "owner"
	skillParamNote        = "note"
	skillParamExpect      = "expect"
	skillParamTo          = "to"
	skillOwnerMe          = "me"
	skillOwnerProjectWord = "project:"
	skillOwnerOrgWord     = "org:"
	skillTimeLayout       = "2006-01-02 15:04"
)

func skillLibraryRoot(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), skillLibraryDir)
}

func skillLibraryOf(store *state.State) *skilllibrary.Library {
	return skilllibrary.Open(skillLibraryRoot(statePathOf(store)), nil)
}

func skillActorOf(ctx context.Context, store *state.State) authz.Actor {
	actor, err := actorOfPrincipal(store, authz.PrincipalFrom(ctx))
	if err != nil {
		return authz.Actor{}
	}
	return actor
}

func skillWriterOf(ctx context.Context, messages *clitext.Messages, store *state.State) (authz.Actor, error) {
	actor, err := actorOfPrincipal(store, authz.PrincipalFrom(ctx))
	if err != nil {
		return authz.Actor{}, skillFailure(messages, err, clitext.HostFaultSkillNoPerson, nil)
	}
	if err := actor.RequireLinked(); err != nil {
		return authz.Actor{}, skillFailure(messages, err, clitext.HostFaultSkillNoPerson, nil)
	}
	return actor, nil
}

func (v skillLibraryVerbs) failure(ctx context.Context, name string, version int, err error) error {
	return skillLibraryError(v.messages, skillActorOf(ctx, v.store).IsLocal(), name, version, err)
}

func skillOwnerOf(messages *clitext.Messages, store *state.State, actor authz.Actor, raw string) (skilllibrary.Owner, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == skillOwnerMe {
		return ownerOrInvalid(messages, skilllibrary.OwnerPerson, actor.Person)
	}
	if name, ok := strings.CutPrefix(text, skillOwnerProjectWord); ok {
		return projectOwnerOf(messages, store, actor, name)
	}
	if name, ok := strings.CutPrefix(text, skillOwnerOrgWord); ok {
		return ownerOrInvalid(messages, skilllibrary.OwnerOrg, name)
	}
	return skilllibrary.Owner{}, skillFailure(messages, nil, clitext.HostFaultSkillOwnerBad, nil)
}

func projectOwnerOf(messages *clitext.Messages, store *state.State, actor authz.Actor, name string) (skilllibrary.Owner, error) {
	unknown := skillFailure(messages, nil, clitext.HostFaultSkillOwnerNone, clitext.Params{clitext.ParamName: name})
	project, found := store.FindProject(name)
	if !found {
		return skilllibrary.Owner{}, unknown
	}
	owner, err := ownerOrInvalid(messages, skilllibrary.OwnerProject, project.ID)
	if err != nil {
		return skilllibrary.Owner{}, err
	}
	if skillVisibleTo(store, actor, owner) != nil {
		return skilllibrary.Owner{}, unknown
	}
	return owner, nil
}

func leaveOrgHoldingSkills(ctx context.Context, messages *clitext.Messages, store *state.State, org, person string) error {
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, org)
	if err != nil {
		return organisation.Unknown(org)
	}
	var held skilllibrary.Holdings
	err = skillLibraryOf(store).HoldingsOf(ctx, owner, func(found skilllibrary.Holdings) error {
		held = found
		return store.LeaveOrg(org, person, found.MayHold())
	})
	if errors.Is(err, organisation.ErrOwnsSkills) {
		return orgSkillsError(messages, skillActorOf(ctx, store).IsLocal(), org, held, err)
	}
	return err
}

func orgSkillsError(messages *clitext.Messages, local bool, org string, held skilllibrary.Holdings, cause error) error {
	if held.Owned() || len(held.Unreadable()) == 0 {
		return skillFailure(messages, cause, clitext.OrgOwnsSkills, clitext.Params{clitext.ParamName: org})
	}
	if !local {
		return skillFailure(messages, cause, clitext.OrgSkillUnreadableHidden, clitext.Params{clitext.ParamName: org})
	}
	return skillFailure(messages, cause, clitext.OrgSkillUnreadable, clitext.Params{clitext.ParamName: org, clitext.ParamSkills: strings.Join(held.Unreadable(), ", ")})
}

func ownerOrInvalid(messages *clitext.Messages, kind skilllibrary.OwnerKind, id string) (skilllibrary.Owner, error) {
	owner, err := skilllibrary.NewOwner(kind, id)
	if err != nil {
		return skilllibrary.Owner{}, skillFailure(messages, err, clitext.HostFaultSkillOwnerBad, nil)
	}
	return owner, nil
}

type bodyFS []byte

func (b bodyFS) Open(name string) (fs.File, error) {
	switch name {
	case ".":
		return bodyDir{info: bodyInfo{name: ".", dir: true}}, nil
	case skillMarkdownFile:
		return bodyFile{Reader: bytes.NewReader(b), info: bodyInfo{name: skillMarkdownFile, size: int64(len(b))}}, nil
	}
	return nil, fs.ErrNotExist
}

func (b bodyFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, fs.ErrNotExist
	}
	return []fs.DirEntry{bodyInfo{name: skillMarkdownFile, size: int64(len(b))}}, nil
}

type bodyInfo struct {
	name string
	size int64
	dir  bool
}

const (
	bodyDirMode  fs.FileMode = 0o555
	bodyFileMode fs.FileMode = 0o600
)

func (i bodyInfo) Name() string { return i.name }

func (i bodyInfo) Size() int64 { return i.size }

func (i bodyInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | bodyDirMode
	}
	return bodyFileMode
}

func (i bodyInfo) ModTime() time.Time { return time.Time{} }

func (i bodyInfo) IsDir() bool { return i.dir }

func (i bodyInfo) Sys() any { return nil }

func (i bodyInfo) Type() fs.FileMode { return i.Mode().Type() }

func (i bodyInfo) Info() (fs.FileInfo, error) { return i, nil }

type bodyFile struct {
	*bytes.Reader

	info bodyInfo
}

func (f bodyFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func (bodyFile) Close() error { return nil }

type bodyDir struct {
	info bodyInfo
}

func (d bodyDir) Stat() (fs.FileInfo, error) { return d.info, nil }

func (bodyDir) Read([]byte) (int, error) { return 0, io.EOF }

func (bodyDir) Close() error { return nil }

func skillContentOf(ctx context.Context, messages *clitext.Messages, actor authz.Actor, in contracts.Input) (fs.FS, func() error, error) {
	body, from := in.Get(skillParamBody), in.Get(skillParamFrom)
	if (body == "") == (from == "") {
		return nil, nil, skillFailure(messages, nil, clitext.HostFaultSkillContent, nil)
	}
	if body != "" {
		return bodyFS(body), func() error { return nil }, nil
	}
	if authz.PrincipalFrom(ctx).Session != "" {
		return nil, nil, skillFailure(messages, nil, clitext.HostFaultSkillFromSession, nil)
	}
	if !actor.IsLocal() {
		return nil, nil, skillFailure(messages, nil, clitext.HostFaultSkillFromLocal, nil)
	}
	root, err := os.OpenRoot(from)
	if err != nil {
		return nil, nil, skillFailure(messages, err, clitext.HostFaultSkillFromRead, clitext.Params{clitext.ParamName: from})
	}
	return root.FS(), root.Close, nil
}

func skillFailure(messages *clitext.Messages, cause error, key clitext.Key, params clitext.Params) error {
	return messages.Failure(i18n.English, cause, key, clitext.Printable(params))
}

func skillLibraryError(messages *clitext.Messages, local bool, name string, version int, err error) error {
	var moved *skilllibrary.VersionMovedError
	var limit *skilllibrary.LimitError
	var corrupt *skilllibrary.CorruptError
	if !local && errors.As(err, &corrupt) && !errors.Is(err, skilllibrary.ErrSkillExists) {
		err = skilllibrary.ErrUnknownSkill
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, skilllibrary.ErrUnknownSkill):
		return skillFailure(messages, skilllibrary.ErrUnknownSkill, clitext.HostFaultSkillUnknown, clitext.Params{clitext.ParamName: name})
	case errors.Is(err, skilllibrary.ErrSkillExists):
		return skillFailure(messages, err, clitext.HostFaultSkillExists, clitext.Params{clitext.ParamName: name})
	case errors.Is(err, skilllibrary.ErrDenied):
		return skillFailure(messages, err, clitext.HostFaultSkillDenied, clitext.Params{clitext.ParamName: name})
	case errors.Is(err, skilllibrary.ErrReadOnly):
		return skillFailure(messages, err, clitext.HostFaultSkillReadOnly, clitext.Params{clitext.ParamName: name})
	case errors.Is(err, skilllibrary.ErrSameContent):
		return skillFailure(messages, err, clitext.HostFaultSkillUnchanged, clitext.Params{clitext.ParamName: name})
	case errors.As(err, &moved):
		return skillFailure(messages, err, clitext.HostFaultSkillMoved, clitext.Params{clitext.ParamName: name, clitext.ParamCurrent: moved.Current, clitext.ParamExpected: moved.Expected})
	case errors.Is(err, skilllibrary.ErrUnknownVersion):
		return skillFailure(messages, err, clitext.HostFaultSkillVersion, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: version})
	case errors.Is(err, skilllibrary.ErrInvalidName):
		return skillFailure(messages, err, clitext.HostFaultSkillNameInvalid, nil)
	case errors.Is(err, skilllibrary.ErrInvalidOwner):
		return skillFailure(messages, err, clitext.HostFaultSkillOwnerBad, nil)
	case errors.Is(err, skilllibrary.ErrNoteTooLong):
		return skillFailure(messages, err, clitext.HostFaultSkillNoteTooLong, clitext.Params{clitext.ParamLimit: skilllibrary.MaxNoteBytes})
	case errors.As(err, &limit):
		return skillFailure(messages, err, clitext.HostFaultSkillLimit, nil)
	case errors.Is(err, skills.ErrRefused), errors.Is(err, skilllibrary.ErrSymlink), errors.Is(err, skilllibrary.ErrNotRegular), errors.Is(err, skilllibrary.ErrNoSkillFile):
		return skillFailure(messages, err, clitext.HostFaultSkillRefused, clitext.Params{clitext.ParamName: name})
	case errors.As(err, &corrupt):
		return skillFailure(messages, err, clitext.HostFaultSkillCorrupt, clitext.Params{clitext.ParamName: name})
	}
	return skillStorageError(messages, name, err)
}

func skillStorageError(messages *clitext.Messages, name string, err error) error {
	var worded *localized.Error
	if errors.As(err, &worded) {
		return err
	}
	slog.Error("the skill library failed", "skill", name, "cause", err)
	return skillFailure(messages, err, clitext.HostFaultSkillStorage, nil)
}

func parseSkillVersion(messages *clitext.Messages, raw string) (int, error) {
	number, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || number < 1 {
		return 0, skillFailure(messages, err, clitext.HostFaultSkillNumber, clitext.Params{clitext.ParamName: raw})
	}
	return number, nil
}

func skillNameOf(messages *clitext.Messages, in contracts.Input) (string, error) {
	name := cli.FirstOperand("", in.Rest)
	if name == "" {
		return "", skillFailure(messages, nil, clitext.HostFaultSkillNameMissing, nil)
	}
	return name, nil
}

func skillSourceLabel(source skilllibrary.Source) string {
	word, err := source.MarshalText()
	if err != nil {
		return ""
	}
	return string(word)
}

func skillOwnerLabel(store *state.State, owner skilllibrary.Owner) string {
	switch owner.Kind() {
	case skilllibrary.OwnerProject:
		if name, ok := store.ProjectNameByID(owner.ID()); ok {
			return skillOwnerProjectWord + name
		}
		return "project:" + owner.ID()
	case skilllibrary.OwnerOrg:
		return skillOwnerOrgWord + owner.ID()
	case skilllibrary.OwnerPerson:
		return "person:" + owner.ID()
	}
	return ""
}

func corruptSkillNames(err error) []string {
	if err == nil {
		return nil
	}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		var names []string
		for _, child := range joined.Unwrap() {
			names = append(names, corruptSkillNames(child)...)
		}
		return names
	}
	var corrupt *skilllibrary.CorruptError
	if errors.As(err, &corrupt) {
		return []string{corrupt.Skill}
	}
	return nil
}

const skillOriginLibrary = "library"

type librarySkills struct {
	rows       []skillRow
	unreadable []string
}

func librarySkillsFor(ctx context.Context, store *state.State) (librarySkills, error) {
	actor := skillActorOf(ctx, store)
	lib := skillLibraryOf(store)
	found, err := lib.List()
	unreadable := corruptSkillNames(err)
	if err != nil && len(unreadable) == 0 {
		return librarySkills{}, err
	}
	var listing librarySkills
	if actor.IsLocal() {
		listing.unreadable = unreadable
	}
	for _, skill := range found {
		if skillVisibleTo(store, actor, skill.Owner()) != nil {
			continue
		}
		listing.rows = append(listing.rows, libraryRowOf(store, lib, skill))
	}
	return listing, nil
}

func libraryRowOf(store *state.State, lib *skilllibrary.Library, skill skilllibrary.Skill) skillRow {
	row := skillRow{
		Name:    skill.Name(),
		Label:   skill.Name(),
		Origin:  skillOriginLibrary,
		Scope:   skillScopeOfOwner(skill.Owner()),
		Version: strconv.Itoa(skill.Current().Number),
		Owner:   skillOwnerLabel(store, skill.Owner()),
		Source:  skillSourceLabel(skill.Source()),
	}
	description, err := libraryDescriptionOf(lib, skill)
	if err != nil {
		row.Unreadable = true
		return row
	}
	row.Description = description
	row.MenuTokens = skills.MenuTokens(skill.Name(), description)
	return row
}

func (l librarySkills) unreadableRows() []skillRow {
	rows := make([]skillRow, 0, len(l.unreadable))
	for _, name := range l.unreadable {
		rows = append(rows, skillRow{Name: name, Label: name, Origin: skillOriginLibrary, Unreadable: true})
	}
	return rows
}

func libraryDescriptionOf(lib *skilllibrary.Library, skill skilllibrary.Skill) (string, error) {
	content, err := lib.OpenVersion(skill.Name(), skill.Current().Number)
	if err != nil {
		return "", err
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	return skills.Describe(content.FS()), nil
}

func skillScopeOfOwner(owner skilllibrary.Owner) string {
	switch owner.Kind() {
	case skilllibrary.OwnerPerson:
		return skillScopeUser
	case skilllibrary.OwnerOrg:
		return skillScopeOrg
	case skilllibrary.OwnerProject:
		return skillScopeProject
	}
	return skillScopeProject
}

func skillsTextWithLibrary(cliMessages *clitext.Messages, lang i18n.Language, hits []contracts.Node, limit int, library librarySkills) string {
	var lines []string
	if len(hits) > 0 || len(library.rows) == 0 {
		if text := skillsText(cliMessages, lang, hits, limit); text != "" {
			lines = append(lines, text)
		}
	}
	for index := range library.rows {
		row := &library.rows[index]
		if row.Unreadable {
			lines = append(lines, cliMessages.For(lang).Text(clitext.HostSkillLibContentUnreadable, clitext.Params{clitext.ParamName: row.Name, clitext.ParamOwner: row.Owner, clitext.ParamSource: row.Source, clitext.ParamVersion: row.Version}))
			continue
		}
		lines = append(lines, cliMessages.For(lang).Text(clitext.HostSkillLibListRow, clitext.Params{clitext.ParamName: row.Name, clitext.ParamOwner: row.Owner, clitext.ParamSource: row.Source, clitext.ParamVersion: row.Version}))
	}
	for _, name := range library.unreadable {
		lines = append(lines, cliMessages.For(lang).Text(clitext.HostSkillLibUnreadable, clitext.Params{clitext.ParamName: name}))
	}
	return strings.Join(lines, "\n")
}
