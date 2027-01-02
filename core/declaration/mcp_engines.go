package declaration

import (
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// MCPEngine is a registered backend that declares where its MCP servers are read from and written to.
type MCPEngine struct {
	Kind        string
	DisplayName string
	Files       backend.MCPFilesDeclaration
}

// MCPEngines returns the registered backends that declare MCP files, in registration order.
func MCPEngines() []MCPEngine {
	var engines []MCPEngine
	backends := plugin.Default.Backends()
	for index := range backends {
		decl := backends[index].Declaration
		if decl == nil || decl.MCPFiles == (backend.MCPFilesDeclaration{}) {
			continue
		}
		engines = append(engines, MCPEngine{Kind: backends[index].Manifest.Kind, DisplayName: backends[index].Manifest.DisplayName, Files: decl.MCPFiles})
	}
	return engines
}
