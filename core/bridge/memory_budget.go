package bridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// MemoryBudgetReader returns the memory recall budget of a session, in estimated tokens, read on every turn.
type MemoryBudgetReader func() (int, error)

// AgentMemoryBudgetReader reads the memory recall budget of the named agent on every call, with a notice floor computed once.
func AgentMemoryBudgetReader(log *slog.Logger, agentsRoot, name string) MemoryBudgetReader {
	return agentMemoryBudgetReader(agentsRoot, name, newBridgeMessages(log))
}

func agentMemoryBudgetReader(agentsRoot, name string, messages *bridgeMessages) MemoryBudgetReader {
	floor := memoryNoticeFloor(messages)
	return func() (int, error) {
		return readAgentMemoryBudget(agentsRoot, name, floor)
	}
}

// AgentMemoryBudget returns the memory recall budget stored for the named agent, or zero, which leaves the recall unbounded, when no agent is named.
func AgentMemoryBudget(log *slog.Logger, agentsRoot, name string) (int, error) {
	return agentMemoryBudgetReader(agentsRoot, name, newBridgeMessages(log))()
}

func readAgentMemoryBudget(agentsRoot, name string, floor int) (int, error) {
	if name == "" {
		return 0, nil
	}
	stored, err := agent.NewStore(agentsRoot).MemoryBudget(name)
	if err != nil {
		return 0, asBudgetReadError(agent.BudgetMemory, err)
	}
	if stored.RecallTokens > 0 && stored.RecallTokens < floor {
		return 0, &memoryBudgetFloorError{Agent: name, Cap: stored.RecallTokens, Minimum: floor}
	}
	return stored.RecallTokens, nil
}

type memoryBudgetFloorError struct {
	Agent   string
	Cap     int
	Minimum int
}

func (e *memoryBudgetFloorError) Error() string {
	return fmt.Sprintf("memory-budget of agent %s caps recall at %d tokens, under the %d tokens of its cut notice", e.Agent, e.Cap, e.Minimum)
}

func memoryNoticeFloor(messages *bridgeMessages) int {
	return noticeFloor(func(lang i18n.Language, tokens int) string {
		return renderMemoryNotice(messages, lang, tokens)
	})
}

func renderMemoryNotice(messages *bridgeMessages, lang i18n.Language, tokens int) string {
	return messages.render(lang, "memory.recall.cut", map[string]any{"Tokens": tokens})
}

func noticeFloor(render func(i18n.Language, int) string) int {
	for tokens := 1; ; tokens++ {
		if longestNotice(render, tokens) <= tokens {
			return tokens
		}
	}
}

func longestNotice(render func(i18n.Language, int) string, tokens int) int {
	longest := 0
	for _, lang := range i18n.Languages() {
		longest = max(longest, contextwindow.EstimateTokens(render(lang, tokens)))
	}
	return longest
}

func isMemoryBudgetRefusal(err error) bool {
	_, isFloor := errors.AsType[*memoryBudgetFloorError](err)
	return isFloor || isBudgetError(err, agent.BudgetMemory) || isBudgetReadError(err, agent.BudgetMemory)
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
	if floor, ok := errors.AsType[*memoryBudgetFloorError](err); ok {
		return messages.render(lang, "memory.budget.floor", map[string]any{agentParam: floor.Agent, "Cap": floor.Cap, "Minimum": floor.Minimum})
	}
	if read, ok := errors.AsType[*budgetReadError](err); ok {
		return messages.render(lang, read.key(), map[string]any{detailParam: budgetCause(read.err)})
	}
	broken, ok := budgetErrorOf(err, agent.BudgetMemory)
	if !ok {
		return skillBudgetText(err, messages, lang)
	}
	key := "memory.budget.malformed"
	if broken.Directory {
		key = "memory.budget.directory"
	}
	return messages.render(lang, key, map[string]any{agentParam: broken.Name, detailParam: budgetCause(broken.Err)})
}

func memoryContext(ctx context.Context, log *slog.Logger, orch contracts.Orchestrator, message string, recallTokens int, lang i18n.Language) string {
	if orch == nil {
		return ""
	}
	if targeted, ok := orch.(contracts.MessageContext); ok && recallTokens > 0 {
		recall := targeted.ContextFor(ctx, message, recallTokens)
		if recall == "" {
			log.Info("no memory recalled for the message within the budget", "budget", recallTokens)
			return ""
		}
		return fitRecall(log, recall, recallTokens, lang)
	}
	recall := orch.Context(ctx)
	if recallTokens <= 0 {
		return recall
	}
	return fitRecall(log, recall, recallTokens, lang)
}

func fitRecall(log *slog.Logger, recall string, recallTokens int, lang i18n.Language) string {
	tokens := contextwindow.EstimateTokens(recall)
	if tokens <= recallTokens {
		return recall
	}
	log.Warn("memory recall is over the budget and is cut", "budget", recallTokens, "tokens", tokens)
	return capRecall(log, recall, recallTokens, lang)
}

func capRecall(log *slog.Logger, recall string, recallTokens int, lang i18n.Language) string {
	notice := newBridgeMessages(log).render(lang, "memory.recall.cut", map[string]any{"Tokens": recallTokens})
	if frame, ok := splitMemoryFrame(recall); ok {
		return cutFramedRecall(frame, recallTokens, notice)
	}
	kept := contextwindow.CutTokens(recall, recallTokens-contextwindow.EstimateTokens(blockSeparator+notice))
	if kept == "" {
		return notice
	}
	return kept + blockSeparator + notice
}

type memoryFrame struct {
	opening string
	body    string
	closing string
}

func splitMemoryFrame(recall string) (memoryFrame, bool) {
	trimmed := strings.TrimRight(recall, " \t\r\n")
	lastLine := strings.LastIndex(trimmed, "\n") + 1
	closing := trimmed[lastLine:]
	if !strings.HasPrefix(closing, "</") || !strings.HasSuffix(closing, ">") {
		return memoryFrame{}, false
	}
	opening := "<" + strings.TrimPrefix(closing, "</")
	firstLine := strings.IndexByte(trimmed, '\n')
	if firstLine < 0 || trimmed[:firstLine] != opening {
		return memoryFrame{}, false
	}
	body := strings.TrimRight(trimmed[firstLine+1:lastLine], "\n")
	return memoryFrame{opening: opening, body: body, closing: closing}, true
}

func cutFramedRecall(frame memoryFrame, recallTokens int, notice string) string {
	tail := blockSeparator + notice + "\n" + frame.closing
	head := frame.opening + "\n"
	kept := contextwindow.CutTokens(frame.body, recallTokens-contextwindow.EstimateTokens(head+tail))
	if kept != "" {
		return head + kept + tail
	}
	framed := head + notice + "\n" + frame.closing
	if contextwindow.EstimateTokens(framed) > recallTokens {
		return notice
	}
	return framed
}
