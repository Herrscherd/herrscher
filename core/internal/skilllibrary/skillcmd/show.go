package skillcmd

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const timeLayout = "2006-01-02 15:04"

type skillView struct {
	reasonFields

	Name            string     `json:"name"`
	Owner           string     `json:"owner"`
	Source          string     `json:"source"`
	Version         int        `json:"version"`
	Author          string     `json:"author"`
	At              time.Time  `json:"at"`
	Digest          string     `json:"digest"`
	Description     string     `json:"description"`
	Files           []string   `json:"files"`
	Menu            int        `json:"menuTokens"`
	Open            int        `json:"openTokens"`
	Body            string     `json:"body"`
	Uses            []setView  `json:"uses,omitempty"`
	Copies          []copyView `json:"copies,omitempty"`
	Edits           []editView `json:"edits,omitempty"`
	ProjectionRoot  string     `json:"projectionRoot,omitempty"`
	ProjectionFault string     `json:"projectionFault,omitempty"`
}

type versionView struct {
	Number int       `json:"number"`
	At     time.Time `json:"at"`
	Digest string    `json:"digest"`
	Author string    `json:"author"`
	Note   string    `json:"note"`
	Origin int       `json:"origin,omitempty"`
}

func (c commands) escapedText(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return c.Messages.For(lang).Text(key, clitext.Printable(params))
}

func escapedLines(text string) string {
	return termpaint.EscapeLines(text).String()
}

func (c commands) show(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.nameOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor := c.reader(ctx)
	session, err := c.sessionFrom(actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, content, err := c.Desk.Open(actor, name)
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	view, err := c.skillViewOf(actor, skill, content.FS())
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	if err := c.placeSkill(actor, &view, session); err != nil {
		return contracts.Result{}, c.storageFault(name, err)
	}
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.skillText(lang, view), nil
	}), nil
}

func (c commands) skillViewOf(actor authz.Actor, skill skilllibrary.Skill, content fs.FS) (skillView, error) {
	current := skill.Current()
	body, err := fs.ReadFile(content, skilllibrary.MarkdownFile)
	if err != nil {
		return skillView{}, err
	}
	description := skills.Describe(content)
	expanded, err := skills.BodyOf(content)
	if err != nil {
		return skillView{}, err
	}
	return skillView{
		Name:        skill.Name(),
		Owner:       c.ownerLabel(actor, skill.Owner()),
		Source:      sourceLabel(skill.Source()),
		Version:     current.Number,
		Author:      current.Author.Person(),
		At:          current.At,
		Digest:      current.Digest,
		Description: description,
		Files:       cli.Rows(filesBeside(content)),
		Menu:        skills.MenuTokens(skill.Name(), description),
		Open:        skills.BodyTokens(expanded),
		Body:        string(body),
	}, nil
}

func (c commands) placeSkill(actor authz.Actor, view *skillView, session skilllibrary.SessionSkills) error {
	copies, err := c.Desk.CopiesIn(actor, c.knownRoots)
	if err != nil {
		return err
	}
	view.Uses = setViews(c.Desk.UsesOf(actor, view.Name))
	view.Copies = copyViews(copies.Found, view.Name, c.hostName())
	view.reasonFields = reasonsByName(session.Standings)[view.Name]
	view.Edits = editViews(session.Edits, view.Name)
	if session.Fault != nil {
		view.ProjectionRoot = session.Fault.Root
		view.ProjectionFault = session.Fault.Err.Error()
	}
	return nil
}

func filesBeside(content fs.FS) []string {
	var others []string
	obs.LogCleanup(fs.WalkDir(content, ".", func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && file != skilllibrary.MarkdownFile {
			others = append(others, path.Clean(file))
		}
		return err
	}))
	slices.Sort(others)
	return others
}

func (c commands) skillText(lang i18n.Language, view skillView) string {
	lines := []string{c.escapedText(lang, clitext.HostSkillLibHeader, clitext.Params{
		clitext.ParamName:    view.Name,
		clitext.ParamOwner:   view.Owner,
		clitext.ParamSource:  view.Source,
		clitext.ParamVersion: view.Version,
		clitext.ParamAuthor:  view.Author,
		clitext.ParamWhen:    view.At.Format(timeLayout),
	})}
	if view.Description != "" {
		lines = append(lines, c.Messages.For(lang).Text(clitext.HostSkillLibDescription, clitext.Params{clitext.ParamDescription: escapedLines(view.Description)}))
	}
	if len(view.Files) > 0 {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibFiles, clitext.Params{clitext.ParamFiles: strings.Join(view.Files, ", ")}))
	}
	lines = append(lines, c.escapedText(lang, clitext.HostSkillLibWeights, clitext.Params{clitext.ParamMenu: view.Menu, clitext.ParamOpen: view.Open}))
	for _, use := range view.Uses {
		lines = append(lines, c.useText(lang, use))
	}
	for _, copied := range view.Copies {
		lines = append(lines, c.copyText(lang, copied))
	}
	if view.reason != 0 {
		lines = append(lines, c.reasonText(lang, view.reasonFields))
	}
	for _, edit := range view.Edits {
		lines = append(lines, c.editText(lang, edit))
	}
	if view.ProjectionFault != "" {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibRootUnreadable, clitext.Params{clitext.ParamRoot: view.ProjectionRoot, clitext.ParamReason: view.ProjectionFault}))
	}
	if view.Body != "" {
		lines = append(lines, "", escapedLines(view.Body))
	}
	return strings.Join(lines, "\n")
}

func (c commands) versions(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.nameOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	skill, err := c.Desk.Skill(c.reader(ctx), name)
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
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
	lang := c.Language()
	return cli.Rendered(cli.Rows(views), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.versionsText(lang, views), nil
	}), nil
}

func (c commands) versionsText(lang i18n.Language, views []versionView) string {
	if len(views) == 0 {
		return c.escapedText(lang, clitext.HostSkillLibNoVersions, nil)
	}
	lines := make([]string, 0, len(views))
	for _, view := range views {
		note := view.Note
		if note == "" && view.Origin > 0 {
			note = c.escapedText(lang, clitext.HostSkillLibCopyOf, clitext.Params{clitext.ParamFrom: view.Origin})
		}
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibVersionRow, clitext.Params{
			clitext.ParamVersion: view.Number,
			clitext.ParamWhen:    view.At.Format(timeLayout),
			clitext.ParamAuthor:  view.Author,
			clitext.ParamNote:    note,
		}))
	}
	return strings.Join(lines, "\n")
}
