package hosted

import (
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// Declared lists the connectors that plugins bring.
func Declared(plugins []plugin.Plugin) []*connector.Connector {
	declared := make([]*connector.Connector, 0, len(plugins))
	for index := range plugins {
		if plugins[index].Connector != nil {
			declared = append(declared, plugins[index].Connector)
		}
	}
	return declared
}
