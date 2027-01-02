package mcpcmd

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

type discoveredFile struct {
	File    string   `json:"file"`
	Label   string   `json:"label"`
	Servers []string `json:"servers"`
}

func (c commands) discover(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		home, err := c.Home()
		if err != nil {
			return contracts.Result{}, err
		}
		discovery := mcpregistry.Discover(home, c.Engines())
		text := c.text()
		return cli.Rendered(discoveredRows(home, discovery.Found), func(*clitext.Messages, i18n.Language) (string, error) {
			return discoveryText(text, home, discovery), nil
		}), nil
	}))
}

func discoveredRows(home string, found []mcpregistry.Found) []discoveredFile {
	rows := make([]discoveredFile, 0, len(found))
	for idx := range found {
		rows = append(rows, discoveredFile{File: found[idx].File, Label: labelOf(home, found[idx].File), Servers: found[idx].Servers})
	}
	return rows
}

func labelOf(home, file string) string {
	rel, err := filepath.Rel(home, file)
	if err != nil {
		return file
	}
	return "~/" + filepath.ToSlash(rel)
}

func discoveryText(text *clitext.Translator, home string, discovery mcpregistry.Discovery) string {
	var body strings.Builder
	for idx := range discovery.Found {
		found := discovery.Found[idx]
		_, _ = body.WriteString(text.Text(clitext.MCPDiscoverLine, clitext.Params{
			clitext.ParamLabel: labelOf(home, found.File),
			clitext.ParamNames: strings.Join(found.Servers, ", "),
		}) + "\n")
	}
	for idx := range discovery.Unread {
		unread := discovery.Unread[idx]
		_, _ = body.WriteString(text.Text(unreadKey(unread.Cause), clitext.Params{clitext.ParamLabel: labelOf(home, unread.File)}) + "\n")
	}
	if len(discovery.Found) == 0 && len(discovery.Unread) == 0 {
		return text.Text(clitext.MCPDiscoverNone, nil)
	}
	return strings.TrimSuffix(body.String(), "\n")
}

func unreadKey(cause error) clitext.Key {
	refused, ok := errors.AsType[*mcpregistry.RefusedError](cause)
	if !ok {
		return clitext.MCPDiscoverRead
	}
	sentences := []struct {
		refusal mcpregistry.Refusal
		key     clitext.Key
	}{
		{mcpregistry.RefusedImportRead, clitext.MCPDiscoverRead},
		{mcpregistry.RefusedImportLink, clitext.MCPDiscoverLink},
		{mcpregistry.RefusedImportNotFile, clitext.MCPDiscoverNotFile},
		{mcpregistry.RefusedImportTooLarge, clitext.MCPDiscoverTooLarge},
		{mcpregistry.RefusedImportParse, clitext.MCPDiscoverParse},
	}
	for _, sentence := range sentences {
		if sentence.refusal == refused.Refusal {
			return sentence.key
		}
	}
	return clitext.MCPDiscoverRefused
}
