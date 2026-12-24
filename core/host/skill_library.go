package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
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

func skillActorOf(ctx context.Context, store *state.State) state.Actor {
	actor, err := actorOfPrincipal(store, principalOf(ctx))
	if err != nil {
		return state.Actor{}
	}
	return actor
}

func skillWriterOf(ctx context.Context, messages *hostMessages, store *state.State) (state.Actor, error) {
	actor, err := actorOfPrincipal(store, principalOf(ctx))
	if err != nil {
		return state.Actor{}, wrapHost(messages, err, msgSkillLibNoPerson, nil)
	}
	if err := actor.RequireLinked(); err != nil {
		return state.Actor{}, wrapHost(messages, err, msgSkillLibNoPerson, nil)
	}
	return actor, nil
}

func skillOwnerOf(messages *hostMessages, store *state.State, actor state.Actor, raw string) (skilllibrary.Owner, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == skillOwnerMe {
		return ownerOrInvalid(messages, skilllibrary.OwnerPerson, actor.Person)
	}
	if name, ok := strings.CutPrefix(text, skillOwnerProjectWord); ok {
		project, found := store.FindProject(name)
		if !found {
			return skilllibrary.Owner{}, wrapHost(messages, nil, msgSkillLibOwnerUnknown, map[string]any{nameParam: name})
		}
		return ownerOrInvalid(messages, skilllibrary.OwnerProject, project.ID)
	}
	if name, ok := strings.CutPrefix(text, skillOwnerOrgWord); ok {
		return ownerOrInvalid(messages, skilllibrary.OwnerOrg, name)
	}
	return skilllibrary.Owner{}, wrapHost(messages, nil, msgSkillLibOwnerInvalid, nil)
}

func ownerOrInvalid(messages *hostMessages, kind skilllibrary.OwnerKind, id string) (skilllibrary.Owner, error) {
	owner, err := skilllibrary.NewOwner(kind, id)
	if err != nil {
		return skilllibrary.Owner{}, wrapHost(messages, err, msgSkillLibOwnerInvalid, nil)
	}
	return owner, nil
}

func skillContentOf(messages *hostMessages, actor state.Actor, in contracts.Input) (fs.FS, func() error, error) {
	body, from := in.Get(skillParamBody), in.Get(skillParamFrom)
	if (body == "") == (from == "") {
		return nil, nil, wrapHost(messages, nil, msgSkillLibContentChoice, nil)
	}
	if body != "" {
		return fstest.MapFS{skillMarkdownFile: &fstest.MapFile{Data: []byte(body)}}, func() error { return nil }, nil
	}
	if !actor.IsLocal() {
		return nil, nil, wrapHost(messages, nil, msgSkillLibFromLocal, nil)
	}
	root, err := os.OpenRoot(from)
	if err != nil {
		return nil, nil, wrapHost(messages, err, msgSkillLibFromRead, map[string]any{nameParam: from})
	}
	return root.FS(), root.Close, nil
}

func skillLibraryError(messages *hostMessages, name string, version int, err error) error {
	var moved *skilllibrary.VersionMovedError
	var limit *skilllibrary.LimitError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, skilllibrary.ErrUnknownSkill):
		return wrapHost(messages, skilllibrary.ErrUnknownSkill, msgSkillLibUnknown, map[string]any{nameParam: name})
	case errors.Is(err, skilllibrary.ErrSkillExists):
		return wrapHost(messages, err, msgSkillLibExists, map[string]any{nameParam: name})
	case errors.Is(err, errSkillDenied):
		return wrapHost(messages, err, msgSkillLibDenied, map[string]any{nameParam: name})
	case errors.Is(err, skilllibrary.ErrReadOnly):
		return wrapHost(messages, err, msgSkillLibReadOnly, map[string]any{nameParam: name})
	case errors.Is(err, skilllibrary.ErrSameContent):
		return wrapHost(messages, err, msgSkillLibUnchanged, map[string]any{nameParam: name})
	case errors.As(err, &moved):
		return wrapHost(messages, err, msgSkillLibMoved, map[string]any{nameParam: name, "Current": moved.Current, "Expected": moved.Expected})
	case errors.Is(err, skilllibrary.ErrUnknownVersion):
		return wrapHost(messages, err, msgSkillLibVersionUnknown, map[string]any{nameParam: name, "Version": version})
	case errors.Is(err, skilllibrary.ErrInvalidName):
		return wrapHost(messages, err, msgSkillLibNameInvalid, nil)
	case errors.Is(err, skilllibrary.ErrInvalidOwner):
		return wrapHost(messages, err, msgSkillLibOwnerInvalid, nil)
	case errors.As(err, &limit):
		return wrapHost(messages, err, msgSkillLibLimit, nil)
	case errors.Is(err, skills.ErrRefused), errors.Is(err, skilllibrary.ErrSymlink), errors.Is(err, skilllibrary.ErrNotRegular), errors.Is(err, skilllibrary.ErrNoSkillFile):
		return wrapHost(messages, err, msgSkillLibRefused, map[string]any{nameParam: name})
	}
	return err
}

func parseSkillVersion(messages *hostMessages, raw string) (int, error) {
	number, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || number < 1 {
		return 0, wrapHost(messages, err, msgSkillLibNumber, map[string]any{nameParam: raw})
	}
	return number, nil
}

func skillNameOf(messages *hostMessages, in contracts.Input) (string, error) {
	name := strings.TrimSpace(firstOperand(in))
	if name == "" {
		return "", wrapHost(messages, nil, msgSkillLibNameMissing, nil)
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
	found, err := skillLibraryOf(store).List()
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
		listing.rows = append(listing.rows, skillRow{
			Name:    skill.Name(),
			Label:   skill.Name(),
			Origin:  skillOriginLibrary,
			Scope:   skillScopeOfOwner(skill.Owner()),
			Version: strconv.Itoa(skill.Current().Number),
			Owner:   skillOwnerLabel(store, skill.Owner()),
			Source:  skillSourceLabel(skill.Source()),
		})
	}
	return listing, nil
}

func skillScopeOfOwner(owner skilllibrary.Owner) string {
	if owner.Kind() == skilllibrary.OwnerPerson {
		return skillScopeUser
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
		lines = append(lines, replyText(cliMessages, lang).Text(clitext.HostSkillLibListRow, clitext.Params{clitext.ParamName: row.Name, clitext.ParamOwner: row.Owner, clitext.ParamSource: row.Source, clitext.ParamVersion: row.Version}))
	}
	for _, name := range library.unreadable {
		lines = append(lines, replyText(cliMessages, lang).Text(clitext.HostSkillLibUnreadable, clitext.Params{clitext.ParamName: name}))
	}
	return strings.Join(lines, "\n")
}
