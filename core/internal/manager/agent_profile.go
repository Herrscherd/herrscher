package manager

import (
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func (h *Handler) agentProfile(name string) (agent.Agent, bool) {
	if name == "" || h.agents == nil {
		return agent.Agent{}, false
	}
	return h.agents.Get(name)
}

func (h *Handler) withAgentCostCap(agentName string, caps budgetCaps) budgetCaps {
	if caps.costGiven {
		return caps
	}
	profile, ok := h.agentProfile(agentName)
	if ok {
		caps.cost = profile.SessionCostBudget
	}
	if caps.cost == 0 {
		caps.cost = h.defaultSessionCost()
	}
	return caps
}
