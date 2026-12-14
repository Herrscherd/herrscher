package manager

import (
	"context"
	"errors"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	newNameParam         = "new-name"
	valueParam           = "value"
	memoryRecallParam    = "memory-recall"
	skillsMenuParam      = "skills-menu"
	skillsExpansionParam = "skills-expansion"
)

func (h *Handler) agentRenameRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	newName, ok := input.Lookup(newNameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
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
	if err := h.agents.Delete(agentName); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.text(clitext.HostAgentDeleted, clitext.Params{clitext.ParamName: agentName})), nil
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

func (h *Handler) setAccountFallback(name, value string) error {
	fallback, err := agent.ParseAccountFallback(value)
	if err != nil {
		return err
	}
	return h.agents.SetAccountFallback(name, fallback)
}

func (h *Handler) agentSetBudgetRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	agentName := slugify(name)
	if recall, given := input.Lookup(memoryRecallParam); given {
		tokens, err := h.budgetTokens(memoryRecallParam, recall)
		if err != nil {
			return contracts.Result{}, err
		}
		if err := h.agents.SetMemoryBudget(agentName, agent.MemoryBudget{RecallTokens: tokens}); err != nil {
			return contracts.Result{}, h.profileError(err)
		}
	}
	if err := h.setSkillsBudgetFlags(agentName, input); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.text(clitext.HostAgentBudgetSet, clitext.Params{clitext.ParamName: agentName})), nil
}

func (h *Handler) setSkillsBudgetFlags(agentName string, input contracts.Input) error {
	menu, hasMenu := input.Lookup(skillsMenuParam)
	expansion, hasExpansion := input.Lookup(skillsExpansionParam)
	if !hasMenu && !hasExpansion {
		return nil
	}
	budget, err := h.agents.SkillsBudget(agentName)
	if err != nil {
		return h.labelled("read skills budget", clitext.HostErrReadVoice, err)
	}
	if hasMenu {
		if budget.MenuTokens, err = h.budgetTokens(skillsMenuParam, menu); err != nil {
			return err
		}
	}
	if hasExpansion {
		if budget.ExpansionTokens, err = h.budgetTokens(skillsExpansionParam, expansion); err != nil {
			return err
		}
	}
	if err := h.agents.SetSkillsBudget(agentName, budget); err != nil {
		return h.profileError(err)
	}
	return nil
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
	valueErr, typed := errors.AsType[*agent.ProfileValueError](err)
	if !typed {
		return err
	}
	return localize(h.messages, h.currentLanguage(), valueErr.Error(), clitext.HostErrAgentValue, clitext.Params{clitext.ParamField: valueErr.Field, clitext.ParamValue: valueErr.Value}, err)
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

func (h *Handler) agentFallbackOff(name string) bool {
	if name == "" || h.agents == nil {
		return false
	}
	profile, ok := h.agents.Get(name)
	return ok && profile.AccountFallback == agent.SwitchOff
}

func (h *Handler) defaultAgent() (string, error) {
	if h.agents == nil {
		return "", nil
	}
	return h.agents.Default()
}
