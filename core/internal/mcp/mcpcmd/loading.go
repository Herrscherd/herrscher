package mcpcmd

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func (c commands) loadingText(server mcp.Record, mode string) string {
	text := c.text()
	reply := text.Text(clitext.MCPLoadingSet, clitext.Params{clitext.ParamName: server.Name, clitext.ParamMode: mode})
	if mode != string(mcp.LoadAlways) || c.Engines == nil {
		return reply
	}
	ignoring := ignoringEngines(c.Engines())
	if len(ignoring) == 0 {
		return reply
	}
	return reply + "\n" + text.Text(clitext.MCPLoadingIgnored, clitext.Params{clitext.ParamNames: strings.Join(ignoring, ", ")})
}

func ignoringEngines(engines []declaration.MCPEngine) []string {
	var names []string
	for idx := range engines {
		if engines[idx].Files.Worktree != "" && !engines[idx].Files.AlwaysLoads {
			names = append(names, engines[idx].DisplayName)
		}
	}
	return names
}
