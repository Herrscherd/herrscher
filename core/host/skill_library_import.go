package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	skillImportAbsent     = "absent"
	skillImportSame       = "same"
	skillImportOlder      = "older"
	skillImportDiverged   = "diverged"
	skillImportTaken      = "taken"
	skillImportUnreadable = "unreadable"
)

type importCandidate struct {
	Name    string
	Root    string
	Dir     string
	Shipped bool
	Link    bool
}

type importRowView struct {
	Name    string `json:"name"`
	Root    string `json:"root"`
	State   string `json:"state"`
	Shipped bool   `json:"shipped"`
	Reason  string `json:"reason,omitempty"`
}

func (v skillLibraryVerbs) importSkill(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	actor, err := skillWriterOf(ctx, v.messages, v.store)
	if err != nil {
		return contracts.Result{}, err
	}
	if !actor.IsLocal() {
		return contracts.Result{}, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillFromLocal, nil)
	}
	name := cli.FirstOperand("", input.Rest)
	from := strings.TrimSpace(input.Get(skillParamFrom))
	if name == "" {
		return v.importListing(actor, from)
	}
	return v.importNamed(ctx, actor, name, from, input)
}

func (v skillLibraryVerbs) importListing(actor authz.Actor, from string) (contracts.Result, error) {
	rows := make([]importRowView, 0)
	for _, root := range importRoots(from, false) {
		candidates, err := importCandidatesIn(root)
		if err != nil {
			if from != "" && root == from {
				return contracts.Result{}, v.fromRefusal(from, err)
			}
			if !errors.Is(err, fs.ErrNotExist) {
				rows = append(rows, importRowView{Root: root, State: skillImportUnreadable, Reason: err.Error()})
			}
			continue
		}
		for _, candidate := range candidates {
			rows = append(rows, v.importRowOf(actor, candidate))
		}
	}
	lang := v.lang()
	return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
		return v.importListingText(lang, rows), nil
	}), nil
}

func (v skillLibraryVerbs) importListingText(lang i18n.Language, rows []importRowView) string {
	if len(rows) == 0 {
		return v.textIn(lang, clitext.HostSkillImportNone, nil)
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		line := v.textIn(lang, clitext.HostSkillImportRow, clitext.Params{
			clitext.ParamName:  row.Name,
			clitext.ParamRoot:  row.Root,
			clitext.ParamState: v.importStateText(lang, row),
		})
		if row.Shipped {
			line += " " + v.textIn(lang, clitext.HostSkillImportShipped, nil)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func skillImportStateKey(state string) clitext.Key {
	switch state {
	case skillImportAbsent:
		return clitext.HostSkillImportAbsent
	case skillImportSame:
		return clitext.HostSkillImportSame
	case skillImportOlder:
		return clitext.HostSkillImportOlder
	case skillImportDiverged:
		return clitext.HostSkillImportDiverged
	default:
		return clitext.HostSkillImportTaken
	}
}

func (v skillLibraryVerbs) importStateText(lang i18n.Language, row importRowView) string {
	if row.State == skillImportUnreadable {
		return v.textIn(lang, clitext.HostSkillImportUnreadable, clitext.Params{clitext.ParamReason: row.Reason})
	}
	return v.textIn(lang, skillImportStateKey(row.State), nil)
}

func (v skillLibraryVerbs) importRowOf(actor authz.Actor, candidate importCandidate) importRowView {
	row := importRowView{Name: candidate.Name, Root: candidate.Root, Shipped: candidate.Shipped}
	if candidate.Link {
		row.State, row.Reason = skillImportUnreadable, skilllibrary.ErrSymlink.Error()
		return row
	}
	inspection, err := inspectSkillDir(candidate.Name, candidate.Dir)
	if err != nil {
		row.State, row.Reason = skillImportUnreadable, err.Error()
		return row
	}
	row.State = v.importStateAgainstLibrary(actor, candidate.Name, inspection.Digest)
	return row
}

func inspectSkillDir(name, dir string) (skilllibrary.Inspection, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return skilllibrary.Inspection{}, err
	}
	inspection, err := skilllibrary.Inspect(name, root.FS())
	if closeErr := root.Close(); err == nil && closeErr != nil {
		return skilllibrary.Inspection{}, closeErr
	}
	return inspection, err
}

func (v skillLibraryVerbs) importStateAgainstLibrary(actor authz.Actor, name, digest string) string {
	skill, err := skillLibraryOf(v.store).Get(name)
	if errors.Is(err, skilllibrary.ErrUnknownSkill) {
		return skillImportAbsent
	}
	if err != nil || skillVisibleTo(v.store, actor, skill.Owner()) != nil {
		return skillImportTaken
	}
	if skill.Current().Digest == digest {
		return skillImportSame
	}
	for _, version := range skill.Versions() {
		if version.Digest == digest {
			return skillImportOlder
		}
	}
	return skillImportDiverged
}

func (v skillLibraryVerbs) importNamed(ctx context.Context, actor authz.Actor, name, from string, input contracts.Input) (contracts.Result, error) {
	candidate, err := v.importCandidateNamed(name, from)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := skillOwnerOf(v.messages, v.store, actor, input.Get(skillParamOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	if candidate.Link {
		return contracts.Result{}, v.failure(ctx, name, 0, skilllibrary.ErrSymlink)
	}
	root, err := os.OpenRoot(candidate.Dir)
	if err != nil {
		return contracts.Result{}, v.messages.Failure(i18n.English, err, clitext.HostFaultSkillFromRead, clitext.Params{clitext.ParamName: candidate.Dir})
	}
	result, err := v.createImported(ctx, actor, name, owner, root.FS(), input)
	if closeErr := root.Close(); err == nil && closeErr != nil {
		return contracts.Result{}, closeErr
	}
	return result, err
}

func (v skillLibraryVerbs) createImported(ctx context.Context, actor authz.Actor, name string, owner skilllibrary.Owner, content fs.FS, input contracts.Input) (contracts.Result, error) {
	author, err := skilllibrary.NewAuthor(actor.Person)
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceImported}
	created, notices, err := skillLibraryOf(v.store).Create(ctx, spec, author, content, input.Get(skillParamNote), skillCreatePermit(v.store, actor))
	if err != nil {
		return contracts.Result{}, v.failure(ctx, name, 0, err)
	}
	view := skillWriteView{Name: name, Owner: skillOwnerLabel(v.store, created.Owner()), Version: created.Current().Number, Findings: findingViews(notices)}
	return v.written(v.lang(), clitext.HostSkillLibImported, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: view.Version}, view), nil
}

func (v skillLibraryVerbs) fromRefusal(from string, cause error) error {
	return v.messages.Failure(i18n.English, cause, clitext.HostFaultSkillFromRead, clitext.Params{clitext.ParamName: from})
}

func (v skillLibraryVerbs) importCandidateNamed(name, from string) (importCandidate, error) {
	if from != "" {
		if _, err := importCandidatesIn(from); err != nil {
			return importCandidate{}, v.fromRefusal(from, err)
		}
	}
	matches := importCandidatesOf(importRoots(from, from != ""))
	matches = slices.DeleteFunc(matches, func(candidate importCandidate) bool { return candidate.Name != name })
	switch len(matches) {
	case 0:
		return importCandidate{}, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillImportNotFound, clitext.Params{clitext.ParamName: name})
	case 1:
		return matches[0], nil
	}
	return importCandidate{}, v.messages.Failure(i18n.English, nil, clitext.HostFaultSkillImportAmbiguous, clitext.Params{clitext.ParamName: name})
}

func importRoots(from string, fromOnly bool) []string {
	if fromOnly {
		return []string{from}
	}
	roots := skills.InstalledRoots()
	if cfg := loadSkillConfig(); cfg != nil {
		roots = append(roots, cfg.SkillRoots()...)
	}
	if from != "" {
		roots = append(roots, from)
	}
	return roots
}

func importCandidatesOf(roots []string) []importCandidate {
	var found []importCandidate
	for _, root := range roots {
		candidates, err := importCandidatesIn(root)
		if err == nil {
			found = append(found, candidates...)
		}
	}
	return found
}

func importCandidatesIn(root string) ([]importCandidate, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	shipped := skills.ShippedNames(root)
	var found []importCandidate
	for _, entry := range entries {
		dir := filepath.Join(root, entry.Name())
		link := entry.Type()&fs.ModeSymlink != 0
		if !link && !entry.IsDir() {
			continue
		}
		if !link && !hasSkillMarker(dir) {
			continue
		}
		found = append(found, importCandidate{Name: entry.Name(), Root: root, Dir: dir, Shipped: shipped[entry.Name()], Link: link})
	}
	return found, nil
}

func hasSkillMarker(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, skillMarkdownFile))
	return err == nil && info.Mode().IsRegular()
}
