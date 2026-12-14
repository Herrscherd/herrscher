package manager

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	newNameParam         = "new-name"
	valueParam           = "value"
	memoryRecallParam    = "memory-recall"
	skillsMenuParam      = "skills-menu"
	skillsExpansionParam = "skills-expansion"
	sessionCostParam     = "session-cost"
)

type budgetPlan struct {
	memory    agent.MemoryBudget
	skills    agent.SkillsBudget
	cost      float64
	setMemory bool
	setSkills bool
	setCost   bool
}

func (h *Handler) agentRenameRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	newName, ok := input.Lookup(newNameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingNewName, clitext.HostErrMissingNewName)
	}
	agentName, targetName := slugify(name), slugify(newName)
	if err := h.refuseWithTokens(agentName); err != nil {
		return contracts.Result{}, err
	}
	if err := h.agents.Rename(agentName, targetName); err != nil {
		return contracts.Result{}, h.profileError(err)
	}
	return contracts.DataResult(h.text(clitext.HostAgentRenamed, clitext.Params{clitext.ParamName: agentName, clitext.ParamNewName: targetName})), nil
}

func (h *Handler) agentDeleteRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	agentName := slugify(name)
	if err := h.refuseWithTokens(agentName); err != nil {
		return contracts.Result{}, err
	}
	linked := h.sessionsNamedAfter(agentName)
	if err := h.agents.Delete(agentName); err != nil {
		return contracts.Result{}, h.profileError(err)
	}
	text := h.text(clitext.HostAgentDeleted, clitext.Params{clitext.ParamName: agentName})
	if len(linked) > 0 {
		text += "\n" + h.text(clitext.HostAgentDeletedSessions, clitext.Params{clitext.ParamName: agentName, clitext.ParamSessions: clitext.Enumeration(linked)})
	}
	return contracts.DataResult(text), nil
}

func (h *Handler) sessionsNamedAfter(agentName string) []string {
	if h.st == nil {
		return nil
	}
	var names []string
	sessions := h.st.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Agent == agentName {
			names = append(names, sessions[index].Name)
		}
	}
	slices.Sort(names)
	return names
}

func (h *Handler) agentSetFieldRun(field string, write func(name, value string) error) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		name, ok := input.Lookup(nameParam)
		if !ok {
			return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
		}
		value, ok := input.Lookup(valueParam)
		if !ok {
			return contracts.Result{}, h.profileError(&agent.ProfileValueError{Field: field, Value: ""})
		}
		agentName := slugify(name)
		if err := write(agentName, value); err != nil {
			return contracts.Result{}, h.profileError(err)
		}
		return contracts.DataResult(h.text(clitext.HostAgentFieldSet, clitext.Params{clitext.ParamName: agentName, clitext.ParamField: field})), nil
	}
}

func (h *Handler) setTags(name, value string) error {
	return h.agents.SetTags(name, parseTagList(value))
}

func (h *Handler) setHost(name, host string) error {
	trimmed := strings.TrimSpace(host)
	if trimmed != "" && trimmed != state.LocalHost && h.knownHost != nil && !h.knownHost(trimmed) {
		return localize(h.messages, h.currentLanguage(), fmt.Sprintf("session wants host %q but %v", trimmed, ErrNoHostRegistered), clitext.HostErrNoHostRegistered, clitext.Params{clitext.ParamHost: trimmed}, ErrNoHostRegistered)
	}
	return h.agents.SetHost(name, host)
}

func (h *Handler) setAccount(name, account string) error {
	if err := h.checkAccount(runtimeChoice{agent: name}, strings.TrimSpace(account)); err != nil {
		return err
	}
	return h.agents.SetAccount(name, account)
}

func (h *Handler) setFallback(name, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "inherit" {
		return h.clearFallback(name, agent.SwitchInherit)
	}
	switch agent.ParseSwitch(trimmed) {
	case agent.SwitchOn:
		return h.agents.SetAccountFallback(name, agent.SwitchOn)
	case agent.SwitchOff:
		return h.clearFallback(name, agent.SwitchOff)
	case agent.SwitchInherit, agent.SwitchUnknown:
	}
	vendor, err := h.fallbackVendor(trimmed)
	if err != nil {
		return err
	}
	return h.agents.SetFallbackModel(name, vendor, trimmed)
}

func (h *Handler) fallbackVendor(modelID string) (string, error) {
	if h.modelOwner == nil {
		return "", h.checkModel("", modelID)
	}
	vendor, err := h.modelOwner(modelID)
	if err != nil {
		return "", err
	}
	return vendor, h.checkModel(vendor, modelID)
}

func (h *Handler) clearFallback(name string, value agent.Switch) error {
	if err := h.agents.SetAccountFallback(name, value); err != nil {
		return err
	}
	return h.agents.SetFallbackModel(name, "", "")
}

func (h *Handler) agentSetBudgetRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	agentName := slugify(name)
	plan, err := h.budgetPlan(agentName, input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := h.applyBudgetPlan(agentName, plan); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.text(clitext.HostAgentBudgetSet, clitext.Params{clitext.ParamName: agentName})), nil
}

func (h *Handler) budgetPlan(agentName string, input contracts.Input) (budgetPlan, error) {
	var plan budgetPlan
	if recall, given := input.Lookup(memoryRecallParam); given {
		tokens, err := h.budgetTokens(memoryRecallParam, recall)
		if err != nil {
			return budgetPlan{}, err
		}
		plan.memory, plan.setMemory = agent.MemoryBudget{RecallTokens: tokens}, true
	}
	menu, hasMenu := input.Lookup(skillsMenuParam)
	expansion, hasExpansion := input.Lookup(skillsExpansionParam)
	if hasMenu || hasExpansion {
		skills, err := h.skillsBudgetPlan(agentName, menu, hasMenu, expansion, hasExpansion)
		if err != nil {
			return budgetPlan{}, err
		}
		plan.skills, plan.setSkills = skills, true
	}
	if cost, given := input.Lookup(sessionCostParam); given {
		dollars, err := h.sessionCostValue(cost)
		if err != nil {
			return budgetPlan{}, err
		}
		plan.cost, plan.setCost = dollars, true
	}
	return plan, nil
}

func (h *Handler) skillsBudgetPlan(agentName, menu string, hasMenu bool, expansion string, hasExpansion bool) (agent.SkillsBudget, error) {
	budget, err := h.agents.SkillsBudget(agentName)
	if err != nil {
		return agent.SkillsBudget{}, localize(h.messages, h.currentLanguage(), fmt.Sprintf("read skills budget of %s: %v", agentName, err), clitext.HostErrAgentSkillsBudgetRead, clitext.Params{clitext.ParamName: agentName}, err)
	}
	if hasMenu {
		if budget.MenuTokens, err = h.budgetTokens(skillsMenuParam, menu); err != nil {
			return agent.SkillsBudget{}, err
		}
	}
	if hasExpansion {
		if budget.ExpansionTokens, err = h.budgetTokens(skillsExpansionParam, expansion); err != nil {
			return agent.SkillsBudget{}, err
		}
	}
	return budget, nil
}

func (h *Handler) applyBudgetPlan(agentName string, plan budgetPlan) error {
	if plan.setMemory {
		if err := h.agents.SetMemoryBudget(agentName, plan.memory); err != nil {
			return h.profileError(err)
		}
	}
	if plan.setSkills {
		if err := h.agents.SetSkillsBudget(agentName, plan.skills); err != nil {
			return h.profileError(err)
		}
	}
	if plan.setCost {
		if err := h.agents.SetSessionCostBudget(agentName, plan.cost); err != nil {
			return h.profileError(err)
		}
	}
	return nil
}

func (h *Handler) sessionCostValue(text string) (float64, error) {
	dollars, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || dollars < 0 || math.IsNaN(dollars) || math.IsInf(dollars, 0) {
		return 0, h.profileError(&agent.ProfileValueError{Field: sessionCostParam, Value: text})
	}
	return dollars, nil
}

func (h *Handler) agentSetDefaultRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, _ := input.Lookup(nameParam)
	agentName := slugify(name)
	if err := h.agents.SetDefault(agentName); err != nil {
		return contracts.Result{}, h.profileError(err)
	}
	if agentName == "" {
		return contracts.DataResult(h.text(clitext.HostAgentDefaultCleared, nil)), nil
	}
	return contracts.DataResult(h.text(clitext.HostAgentDefaultSet, clitext.Params{clitext.ParamName: agentName})), nil
}

func (h *Handler) budgetTokens(field, text string) (int, error) {
	tokens, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || tokens < 0 {
		return 0, h.profileError(&agent.ProfileValueError{Field: field, Value: text})
	}
	return tokens, nil
}

func (h *Handler) refuseWithTokens(name string) error {
	for _, present := range h.tokenPresence(name) {
		if present {
			return localize(h.messages, h.currentLanguage(), ErrAgentHasTokens.Error(), clitext.HostErrAgentHasBot, clitext.Params{clitext.ParamName: name}, ErrAgentHasTokens)
		}
	}
	return nil
}

func (h *Handler) profileError(err error) error {
	if valueErr, typed := errors.AsType[*agent.ProfileValueError](err); typed {
		return localize(h.messages, h.currentLanguage(), valueErr.Error(), clitext.HostErrAgentValue, clitext.Params{clitext.ParamField: valueErr.Field, clitext.ParamValue: valueErr.Value}, err)
	}
	if notFound, typed := errors.AsType[*agent.NotFoundError](err); typed {
		return localize(h.messages, h.currentLanguage(), notFound.Error(), clitext.HostErrAgentNotFound, clitext.Params{clitext.ParamName: notFound.Name}, err)
	}
	if exists, typed := errors.AsType[*agent.ExistsError](err); typed {
		return localize(h.messages, h.currentLanguage(), exists.Error(), clitext.HostErrAgentExists, clitext.Params{clitext.ParamName: exists.Name}, err)
	}
	if invalid, typed := errors.AsType[*agent.InvalidNameError](err); typed {
		return localize(h.messages, h.currentLanguage(), invalid.Error(), clitext.HostErrAgentInvalidName, clitext.Params{clitext.ParamName: invalid.Name}, err)
	}
	return err
}

func parseTagList(text string) []string {
	var tags []string
	for part := range strings.SplitSeq(text, ",") {
		if tag := strings.TrimSpace(part); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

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
	return caps
}

func (h *Handler) defaultAgent() string {
	if h.agents == nil {
		return ""
	}
	name, err := h.agents.Default()
	if err != nil {
		h.log.Warn("default agent ignored, its file cannot be read", "err", err)
		return ""
	}
	if name == "" {
		return ""
	}
	if _, ok := h.agents.Get(name); !ok {
		h.log.Warn("default agent ignored, the agent it names does not exist", "agent", name)
		return ""
	}
	return name
}
