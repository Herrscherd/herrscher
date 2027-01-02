package skillcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	projectionNative  = "native"
	projectionRelayed = "relayed"
)

type projectionRow struct {
	Provider string `json:"provider"`
	Name     string `json:"name,omitempty"`
	Mode     string `json:"mode"`
}

func (c commands) projections(_ context.Context, _ command.Input) (contracts.Result, error) {
	rows := projectionRowsOf(c.engines())
	lang := c.Language()
	return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.projectionsText(lang, rows), nil
	}), nil
}

func (c commands) engines() []AgentEngine {
	if c.Engines == nil {
		return nil
	}
	return c.Engines()
}

func projectionRowsOf(engines []AgentEngine) []projectionRow {
	rows := make([]projectionRow, 0, len(engines))
	for _, engine := range engines {
		row := projectionRow{Provider: engine.Provider, Name: engine.Name, Mode: projectionRelayed}
		if engine.SkillsDir != "" {
			row.Mode = projectionNative
		}
		rows = append(rows, row)
	}
	return rows
}

func (c commands) projectionsText(lang i18n.Language, rows []projectionRow) string {
	texts := c.Messages.For(lang)
	if len(rows) == 0 {
		return texts.Text(clitext.HostSkillProjectionsNone, nil)
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		name := row.Name
		if name == "" {
			name = row.Provider
		}
		lines = append(lines, c.escapedText(lang, clitext.HostSkillProjectionRow, clitext.Params{
			clitext.ParamName: name,
			clitext.ParamKind: row.Provider,
			clitext.ParamMode: texts.Text(projectionModeKey(row.Mode), nil),
		}))
	}
	return strings.Join(lines, "\n")
}

func projectionModeKey(mode string) clitext.Key {
	if mode == projectionNative {
		return clitext.HostSkillProjectionNative
	}
	return clitext.HostSkillProjectionRelayed
}
