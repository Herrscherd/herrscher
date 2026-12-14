package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDeriveReadsTheRoleAndTheAgentAnswerOfEachList(t *testing.T) {
	cases := []struct {
		name        string
		path        []string
		contributed bool
		role        contracts.Role
		agents      contracts.Agents
	}{
		{name: "viewer verb", path: []string{"session", "list"}, role: contracts.Viewer, agents: contracts.AgentsRun},
		{name: "agent verb outside viewer", path: []string{"session", "pr", "open"}, role: contracts.Member, agents: contracts.AgentsRun},
		{name: "role map exempt from operator deny", path: []string{"role", "map", "add"}, role: contracts.Operator, agents: contracts.AgentsNever},
		{name: "role family for owner only", path: []string{"role", "grant"}, role: contracts.Owner, agents: contracts.AgentsNever},
		{name: "project family never for sessions", path: []string{"project", "create"}, role: contracts.Operator, agents: contracts.AgentsNever},
		{name: "escalable agent denial", path: []string{"approve", "rule"}, role: contracts.Operator, agents: contracts.AgentsAsk},
		{name: "contributed verb", path: []string{"alpha", "keyed", "key"}, contributed: true, role: contracts.Operator, agents: contracts.AgentsRun},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			role, agents := Derive(tc.path, tc.contributed)
			if role != tc.role || agents != tc.agents {
				t.Fatalf("Derive(%v, %t) = (%v, %v), want (%v, %v)", tc.path, tc.contributed, role, agents, tc.role, tc.agents)
			}
		})
	}
}
