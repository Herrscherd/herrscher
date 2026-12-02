package bridge

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// MemoryBudgetReader returns the memory recall budget of a session, in estimated tokens. The bridge calls it on every turn, so an edit to the budget applies from the next turn on.
type MemoryBudgetReader func() (int, error)

// AgentMemoryBudgetReader reads the memory recall budget stored for the named agent on every call.
func AgentMemoryBudgetReader(agentsRoot, name string) MemoryBudgetReader {
	return func() (int, error) {
		return AgentMemoryBudget(agentsRoot, name)
	}
}

// AgentMemoryBudget returns the memory recall budget stored for the named agent, or zero, which leaves the recall unbounded, when no agent is named.
func AgentMemoryBudget(agentsRoot, name string) (int, error) {
	if name == "" {
		return 0, nil
	}
	stored, err := agent.NewStore(agentsRoot).MemoryBudget(name)
	if err != nil {
		return 0, err
	}
	return stored.RecallTokens, nil
}

func isMemoryBudgetRefusal(err error) bool {
	_, ok := errors.AsType[*agent.MemoryBudgetError](err)
	return ok
}

func budgetRefusal(skillErr, memoryErr error) error {
	if isSkillBudgetRefusal(skillErr) {
		return skillErr
	}
	if isMemoryBudgetRefusal(memoryErr) {
		return memoryErr
	}
	return nil
}

func budgetRefusalText(err error, messages *bridgeMessages, lang i18n.Language) string {
	broken, ok := errors.AsType[*agent.MemoryBudgetError](err)
	if !ok {
		return skillBudgetText(err, messages, lang)
	}
	key := "memory.budget.malformed"
	if broken.Directory {
		key = "memory.budget.directory"
	}
	return messages.render(lang, key, map[string]any{"Agent": broken.Name, detailParam: budgetCause(broken.Err)})
}

func memoryContext(ctx context.Context, orch contracts.Orchestrator, message string, recallTokens int, lang i18n.Language) string {
	if orch == nil {
		return ""
	}
	if targeted, ok := orch.(contracts.MessageContext); ok && recallTokens > 0 {
		return capRecall(targeted.ContextFor(ctx, message, recallTokens), recallTokens, lang)
	}
	recall := orch.Context(ctx)
	if recallTokens <= 0 {
		return recall
	}
	return capRecall(recall, recallTokens, lang)
}

func capRecall(recall string, recallTokens int, lang i18n.Language) string {
	if contextwindow.EstimateTokens(recall) <= recallTokens {
		return recall
	}
	notice := newBridgeMessages().render(lang, "memory.recall.cut", map[string]any{"Tokens": recallTokens})
	kept := contextwindow.CutTokens(recall, recallTokens-contextwindow.EstimateTokens(blockSeparator+notice))
	if kept == "" {
		return notice
	}
	return kept + blockSeparator + notice
}
