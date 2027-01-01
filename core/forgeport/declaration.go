package forgeport

import (
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// Declaration returns the declaration of the only forge plugin, or nil when there is none or several.
func Declaration() *forge.Declaration {
	declared, ok := soleForge()
	if !ok {
		return nil
	}
	return declared.ForgeDeclaration
}

// IdentityKey returns the identity key of the only forge plugin declaration, or the empty string.
func IdentityKey() string {
	declaration := Declaration()
	if declaration == nil {
		return ""
	}
	return declaration.IdentityKey
}

// DefaultHost returns the default host of the connector of the only forge family, or the empty string.
func DefaultHost() string {
	family := Family()
	if family == "" {
		return ""
	}
	plugins := plugin.Default.Connectors()
	for index := range plugins {
		connector := plugins[index].Connector
		if connector.Family() != family {
			continue
		}
		kinds := connector.Kinds()
		for index := range kinds {
			if kinds[index].DefaultHost != "" {
				return kinds[index].DefaultHost
			}
		}
	}
	return ""
}
