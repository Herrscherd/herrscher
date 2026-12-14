package authz

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Derive returns the lowest human role and the agent answer that the lists of this package give the verb, which is what a command node of the tree declares.
func Derive(path []string, contributed bool) (contracts.Role, contracts.Agents) {
	verb := strings.Join(path, " ")
	return humanRole(verb, contributed), agentAnswer(verb, contributed)
}

func humanRole(verb string, contributed bool) contracts.Role {
	switch {
	case permits(RoleViewer, verb, contributed, NotConnector):
		return contracts.Viewer
	case permits(RoleMember, verb, contributed, NotConnector):
		return contracts.Member
	case permits(RoleOperator, verb, contributed, NotConnector):
		return contracts.Operator
	}
	return contracts.Owner
}

func agentAnswer(verb string, contributed bool) contracts.Agents {
	switch {
	case isNeverForSessions(verb, NotConnector):
		return contracts.AgentsNever
	case permits(RoleAgent, verb, contributed, NotConnector):
		return contracts.AgentsRun
	}
	return contracts.AgentsAsk
}
