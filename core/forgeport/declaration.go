package forgeport

import contracts "github.com/Herrscherd/herrscher-contracts"

// Declaration returns the first forge plugin declaration, or nil when there is none.
func Declaration() *contracts.ForgeDeclaration {
	plugins := contracts.Default.Forges()
	if len(plugins) == 0 {
		return nil
	}
	return plugins[0].ForgeDeclaration
}

// IdentityKey returns the identity key of the first forge plugin declaration, or the empty string.
func IdentityKey() string {
	declaration := Declaration()
	if declaration == nil {
		return ""
	}
	return declaration.IdentityKey
}

// DefaultHost returns the default host of the first connector of the forge family, or the empty string.
func DefaultHost() string {
	plugins := contracts.Default.Connectors()
	for index := range plugins {
		connector := plugins[index].Connector
		if connector.Family() != Family() {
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
