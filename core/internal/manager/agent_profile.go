package manager

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func (h *Handler) agentProfile(name string) (agent.Agent, bool) {
	if name == "" || h.agents == nil {
		return agent.Agent{}, false
	}
	return h.agents.Get(name)
}

func (h *Handler) agentFallbackOff(name string) bool {
	profile, ok := h.agentProfile(name)
	return ok && profile.AccountFallback == agent.SwitchOff
}

func (h *Handler) fallbackModelWhenUnavailable(runtime runtimeChoice, notice *contracts.Notice, local bool) (runtimeChoice, *contracts.Notice) {
	profile, ok := h.agentProfile(runtime.agent)
	if !ok || profile.FallbackModel == "" {
		return runtime, nil
	}
	current := h.vendorOf(runtime)
	vendor := profile.FallbackVendor
	if vendor == "" {
		vendor = current
	}
	if notice != nil && notice.Code == contracts.CodeAccountNoQuota {
		next, _ := h.takeFallbackModel(runtime, profile, vendor)
		return next, nil
	}
	if !local || vendor == current || !h.vendorDown(current) {
		return runtime, nil
	}
	if h.vendorDown(vendor) {
		return runtime, &contracts.Notice{Code: contracts.CodeAgentFallbackDown, Args: []contracts.Arg{contracts.Text("Vendor", current), contracts.Text("FallbackVendor", vendor)}}
	}
	next, taken := h.takeFallbackModel(runtime, profile, vendor)
	if !taken {
		return runtime, nil
	}
	h.log.Warn("agent fallback model taken, its vendor is down", "agent", runtime.agent, "vendor", current, "model", profile.FallbackModel, "fallback_vendor", vendor)
	return next, &contracts.Notice{Code: contracts.CodeAgentVendorDown, Args: []contracts.Arg{contracts.Text("Vendor", current), contracts.Text("Model", profile.FallbackModel)}}
}

func (h *Handler) takeFallbackModel(runtime runtimeChoice, profile agent.Agent, vendor string) (runtimeChoice, bool) {
	if err := h.checkModel(vendor, profile.FallbackModel); err != nil {
		h.log.Warn("agent fallback model skipped, it does not fit the vendor", "agent", runtime.agent, "model", profile.FallbackModel, "vendor", vendor, "err", err)
		return runtime, false
	}
	if err := h.checkEffectiveBackend(vendor, runtime.cmd, profile.FallbackModel); err != nil {
		h.log.Warn("agent fallback model skipped, its vendor is switched off or its configuration unreadable", "agent", runtime.agent, "model", profile.FallbackModel, "vendor", vendor, "err", err)
		return runtime, false
	}
	if profile.FallbackVendor != "" {
		runtime.vendor = profile.FallbackVendor
	}
	runtime.model = profile.FallbackModel
	return runtime, true
}

func (h *Handler) vendorDown(vendor string) bool {
	return vendor != "" && h.outage != nil && h.outage.Down(vendor)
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

func (h *Handler) defaultAgent() string {
	if h.agents == nil {
		return ""
	}
	return agent.DefaultInUse(h.agents, h.log)
}
