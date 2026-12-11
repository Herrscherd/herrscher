package host

import (
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func parseMCPImport(from string, raw []byte) ([]agent.MCPServer, error) {
	format, ok := declaration.MCPConfig(filepath.Ext(from))
	if !ok {
		return agent.ParseMCPServers(raw)
	}
	document, err := format.Decode(raw)
	if err != nil {
		return nil, err
	}
	return agent.ParseMCPServers(document)
}
