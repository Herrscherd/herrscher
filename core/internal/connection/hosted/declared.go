package hosted

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Declared lists the connectors that plugins bring.
func Declared(plugins []contracts.Plugin) []*contracts.Connector {
	declared := make([]*contracts.Connector, 0, len(plugins))
	for index := range plugins {
		if plugins[index].Connector != nil {
			declared = append(declared, plugins[index].Connector)
		}
	}
	return declared
}
