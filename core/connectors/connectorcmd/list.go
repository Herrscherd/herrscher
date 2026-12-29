package connectorcmd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func (c *Commands) list(ctx context.Context, _ command.Input) (contracts.Result, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	visible, err := c.needs.Service.Visible(ctx, caller)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.language(ctx)
	return cli.Rendered(visible, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.listText(lang, visible), nil
	}), nil
}

func (c *Commands) listText(lang i18n.Language, visible []connectors.Listing) string {
	if len(visible) == 0 {
		return c.textIn(lang, clitext.HostConnectorNone, clitext.Params{clitext.ParamFamily: c.family})
	}
	lines := make([]string, 0, len(visible))
	for _, listed := range visible {
		lines = append(lines, c.listingLine(lang, listed))
	}
	return strings.Join(lines, "\n")
}

func (c *Commands) listingLine(lang i18n.Language, listed connectors.Listing) string {
	var access strings.Builder
	access.WriteString(listed.Default.String())
	for _, agent := range slices.Sorted(maps.Keys(listed.Agents)) {
		access.WriteString(", " + agent + ": " + listed.Agents[agent].String())
	}
	line := fmt.Sprintf("%s  %s  %s  %s", listed.Name, listed.Kind, listed.FolderList(), access.String())
	if listed.NeedsReconnect {
		line += "  " + c.textIn(lang, clitext.HostConnectorNeedsReconnect, nil)
	}
	if listed.TokensUnreadable {
		line += "  " + c.textIn(lang, clitext.HostConnectorTokensUnreadable, nil)
	}
	return line
}

func (c *Commands) usage(ctx context.Context, _ command.Input) (contracts.Result, error) {
	report, err := c.needs.Service.Usage(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.language(ctx)
	return cli.Rendered(report, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.usageText(lang, report), nil
	}), nil
}

func (c *Commands) usageText(lang i18n.Language, report connectors.Report) string {
	lines := make([]string, 0, len(report.Sessions)+len(report.Trees)+1)
	for _, session := range report.Sessions {
		lines = append(lines, fmt.Sprintf("%s  %s  %d", session.Session, session.Tree, session.Bytes))
	}
	for _, tree := range slices.Sorted(maps.Keys(report.Trees)) {
		lines = append(lines, c.textIn(lang, clitext.HostConnectorUsageTree, clitext.Params{clitext.ParamName: tree, clitext.ParamBytes: report.Trees[tree]}))
	}
	lines = append(lines, c.textIn(lang, clitext.HostConnectorUsageTotal, clitext.Params{clitext.ParamBytes: report.Total, clitext.ParamLimit: connectors.JournalMaxBytes}))
	return strings.Join(lines, "\n")
}
