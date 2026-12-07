package main

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	discord "github.com/Herrscherd/herrscher-discord-gateway"
)

func effectOfLevel(level contracts.Level) contracts.Effect {
	switch level {
	case contracts.LevelRead:
		return contracts.EffectRead
	case contracts.LevelWrite:
		return contracts.EffectWrite
	case contracts.LevelSend:
		return contracts.EffectSend
	case contracts.LevelAdmin:
		return contracts.EffectAdmin
	}
	return contracts.Effect(0)
}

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

func TestTheDeclaredLevelOfEveryConnectorOperationMatchesItsEffect(t *testing.T) {
	var mismatched []string
	for _, plugin := range contracts.Default.Connectors() {
		if plugin.Connector == nil {
			continue
		}
		for _, operation := range plugin.Connector.Operations() {
			verb := plugin.Connector.Family() + " " + operation.Name
			access, ok := contracts.AccessOf(verb)
			if ok && effectOfLevel(access.Level) != operation.Effect {
				mismatched = append(mismatched, verb+" declares "+string(access.Level)+" but has effect "+operation.Effect.String())
			}
		}
	}
	if len(mismatched) > 0 {
		t.Fatalf("declared levels that the connector effect does not follow: %v", mismatched)
	}
}

func TestEveryGatewayVerbIsDeclaredInTheAccessTable(t *testing.T) {
	gateway := &discord.Gateway{}
	var undeclared []string
	for _, command := range gateway.Commands() {
		verb := strings.Join(command.Path, " ")
		if _, ok := contracts.AccessOf(verb); !ok {
			undeclared = append(undeclared, verb)
		}
	}
	if len(undeclared) > 0 {
		t.Fatalf("gateway verbs missing from contracts.AccessOf: %v", undeclared)
	}
}
