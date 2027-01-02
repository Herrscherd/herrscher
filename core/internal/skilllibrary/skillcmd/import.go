package skillcmd

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

const stateUnreadable = "unreadable"

type importRow struct {
	Name    string `json:"name"`
	Root    string `json:"root"`
	State   string `json:"state"`
	Shipped bool   `json:"shipped"`
	Reason  string `json:"reason,omitempty"`
	text    clitext.Key
}

func (c commands) importSkill(ctx context.Context, input command.Input) (contracts.Result, error) {
	actor, err := c.writer(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if !actor.IsLocal() {
		return contracts.Result{}, c.failure(nil, clitext.HostFaultSkillFromLocal, nil)
	}
	name := cli.FirstOperand("", input.Rest)
	from := strings.TrimSpace(input.Get(paramFrom))
	if from != "" {
		if _, err := skilllibrary.ImportablesIn(from); err != nil {
			return contracts.Result{}, c.unreadableSource(from, err)
		}
	}
	if name == "" {
		return c.importables(actor, from), nil
	}
	return c.importNamed(ctx, actor, name, from, input)
}

func (c commands) knownRoots() []string {
	return slices.Concat(skills.InstalledRoots(), c.Settings().Roots)
}

func (c commands) importNamed(ctx context.Context, actor authz.Actor, name, from string, input command.Input) (contracts.Result, error) {
	roots := []string{from}
	if from == "" {
		roots = c.knownRoots()
	}
	candidate, err := skilllibrary.FindImportable(roots, name)
	if err != nil {
		return contracts.Result{}, c.searchFault(name, err)
	}
	owner, err := c.ownerOf(actor, input.Get(paramOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	imported, err := c.Desk.Import(ctx, actor, candidate, owner, input.Get(paramNote))
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	return c.written(actor, clitext.HostSkillLibImported, clitext.Params{clitext.ParamName: imported.Skill.Name(), clitext.ParamVersion: imported.Skill.Current().Number}, imported), nil
}

func (c commands) searchFault(name string, err error) error {
	key := clitext.Key(clitext.HostFaultSkillImportNotFound)
	if errors.Is(err, skilllibrary.ErrAmbiguousImportable) {
		key = clitext.HostFaultSkillImportAmbiguous
	}
	return c.failure(err, key, clitext.Params{clitext.ParamName: name})
}

func (c commands) importables(actor authz.Actor, from string) contracts.Result {
	roots := c.knownRoots()
	if from != "" {
		roots = append(roots, from)
	}
	rows := make([]importRow, 0)
	for _, root := range roots {
		rows = append(rows, c.importRowsOf(actor, root)...)
	}
	lang := c.Language()
	return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.importablesText(lang, rows), nil
	})
}

func (c commands) importRowsOf(actor authz.Actor, root string) []importRow {
	candidates, err := skilllibrary.ImportablesIn(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []importRow{importRow{Root: root}.unreadable(err)}
	}
	rows := make([]importRow, 0, len(candidates))
	for _, candidate := range candidates {
		found := importRow{Name: candidate.Name, Root: candidate.Root, Shipped: candidate.Shipped}
		standing, err := c.Desk.Compare(actor, candidate)
		if err != nil {
			rows = append(rows, found.unreadable(err))
			continue
		}
		found.State, found.text = importStateOf(standing)
		rows = append(rows, found)
	}
	return rows
}

func (r importRow) unreadable(cause error) importRow {
	r.State, r.Reason, r.text = stateUnreadable, cause.Error(), clitext.HostSkillImportUnreadable
	return r
}

func importStateOf(standing skilllibrary.ImportState) (string, clitext.Key) {
	switch standing {
	case skilllibrary.ImportAbsent:
		return "absent", clitext.HostSkillImportAbsent
	case skilllibrary.ImportSame:
		return "same", clitext.HostSkillImportSame
	case skilllibrary.ImportOlder:
		return "older", clitext.HostSkillImportOlder
	case skilllibrary.ImportDiverged:
		return "diverged", clitext.HostSkillImportDiverged
	case skilllibrary.ImportTaken:
		return "taken", clitext.HostSkillImportTaken
	}
	return "taken", clitext.HostSkillImportTaken
}

func (c commands) importablesText(lang i18n.Language, rows []importRow) string {
	texts := c.Messages.For(lang)
	if len(rows) == 0 {
		return texts.Text(clitext.HostSkillImportNone, nil)
	}
	lines := make([]string, 0, len(rows))
	for _, found := range rows {
		line := c.escapedText(lang, clitext.HostSkillImportRow, clitext.Params{
			clitext.ParamName:  found.Name,
			clitext.ParamRoot:  found.Root,
			clitext.ParamState: texts.Text(found.text, found.stateParams()),
		})
		if found.Shipped {
			line += " " + texts.Text(clitext.HostSkillImportShipped, nil)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (r importRow) stateParams() clitext.Params {
	if r.Reason == "" {
		return nil
	}
	return clitext.Params{clitext.ParamReason: r.Reason}
}
