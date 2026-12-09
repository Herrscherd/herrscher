package forgeport

import contracts "github.com/Herrscherd/herrscher-contracts"

// Declaration returns the declaration of the only forge plugin, or nil when there is none or several.
func Declaration() *contracts.ForgeDeclaration {
	plugin, ok := soleForge()
	if !ok {
		return nil
	}
	return plugin.ForgeDeclaration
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
	plugins := contracts.Default.Connectors()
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
