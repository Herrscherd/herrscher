package bridge

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
)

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

type recallItems struct {
	count *int
	keys  []string
}

func memoryContext(ctx context.Context, log *slog.Logger, orch contracts.Orchestrator, message string, recallTokens int, lang i18n.Language) (string, recallItems) {
	if orch == nil {
		return "", recallItems{count: countOf(0)}
	}
	if targeted, ok := orch.(contracts.MessageContext); ok && recallTokens > 0 {
		recall, items := messageRecall(ctx, log, targeted, message, recallTokens)
		if recall == "" {
			log.Info("no memory recalled for the message within the budget", "budget", recallTokens)
			return "", items
		}
		return fitRecall(log, recall, recallTokens, lang, items)
	}
	recall, items := contextRecall(ctx, log, orch)
	if recallTokens <= 0 {
		return recall, items
	}
	return fitRecall(log, recall, recallTokens, lang, items)
}

func messageRecall(ctx context.Context, log *slog.Logger, targeted contracts.MessageContext, message string, recallTokens int) (string, recallItems) {
	if counting, ok := targeted.(contracts.CountedContext); ok {
		recall, nodes := counting.ContextForWithItems(ctx, message, recallTokens)
		return recall, recalledItems(log, nodes)
	}
	return targeted.ContextFor(ctx, message, recallTokens), recallItems{}
}

func contextRecall(ctx context.Context, log *slog.Logger, orch contracts.Orchestrator) (string, recallItems) {
	if counting, ok := orch.(contracts.CountedContext); ok {
		recall, nodes := counting.ContextWithItems(ctx)
		return recall, recalledItems(log, nodes)
	}
	return orch.Context(ctx), recallItems{}
}

func recalledItems(log *slog.Logger, nodes []contracts.Node) recallItems {
	items := recallItems{count: countOf(len(nodes))}
	keys := make([]string, 0, len(nodes))
	unique := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		if node.Key == "" || unique[node.Key] {
			log.Warn("memory recall keys are not unique and non-empty; the recall sends its count without keys", "count", len(nodes))
			return items
		}
		unique[node.Key] = true
		keys = append(keys, node.Key)
	}
	items.keys = keys
	return items
}

func countOf(n int) *int {
	return &n
}

func fitRecall(log *slog.Logger, recall string, recallTokens int, lang i18n.Language, items recallItems) (string, recallItems) {
	tokens := contextwindow.EstimateTokens(recall)
	if tokens <= recallTokens {
		return recall, items
	}
	log.Warn("memory recall is over the budget and is cut", "budget", recallTokens, "tokens", tokens)
	return capRecall(log, recall, recallTokens, lang), recallItems{}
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
