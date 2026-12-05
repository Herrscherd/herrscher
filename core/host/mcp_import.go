package host

import (
	"encoding/json"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type codexMCPConfig struct {
	MCPServers map[string]codexMCPServer `toml:"mcp_servers"`
}

type codexMCPServer struct {
	Command string            `json:"command" toml:"command"`
	Args    []string          `json:"args" toml:"args"`
	URL     string            `json:"url" toml:"url"`
	Env     map[string]string `json:"env" toml:"env"`
}

func parseMCPImport(from string, raw []byte) ([]agent.MCPServer, error) {
	if filepath.Ext(from) == ".toml" {
		return parseCodexMCPImport(raw)
	}
	return agent.ParseMCPServers(raw)
}

func parseCodexMCPImport(raw []byte) ([]agent.MCPServer, error) {
	var config codexMCPConfig
	if err := toml.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	document, err := json.Marshal(map[string]any{"mcpServers": config.MCPServers})
	if err != nil {
		return nil, err
	}
	return agent.ParseMCPServers(document)
}
