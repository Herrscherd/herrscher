package main

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEveryCompiledConnectorOperationIsDeclaredInTheAccessTable(t *testing.T) {
	var undeclared []string
	for _, plugin := range contracts.Default.Connectors() {
		if plugin.Connector == nil {
			continue
		}
		for _, operation := range plugin.Connector.Operations() {
			verb := plugin.Connector.Family() + " " + operation.Name
			if _, ok := contracts.AccessOf(verb); !ok {
				undeclared = append(undeclared, verb)
			}
		}
	}
	if len(undeclared) > 0 {
		t.Fatalf("connector operations missing from contracts.AccessOf: %v", undeclared)
	}
}
