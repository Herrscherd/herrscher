package bridge

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

type countingRecallOrch struct {
	memBudgetDigestOrch

	recall string
	count  int
}

func (o countingRecallOrch) ContextFor(context.Context, string, int) string {
	return o.recall
}

func (o countingRecallOrch) ContextForWithItems(context.Context, string, int) (string, []memory.Node) {
	return o.recall, make([]memory.Node, o.count)
}

func (o countingRecallOrch) ContextWithItems(context.Context) (string, []memory.Node) {
	return o.recall, make([]memory.Node, o.count)
}

func TestMemoryContextCountsEachInjectedRecall(t *testing.T) {
	recall := "## one\nfirst\n\n## two\nsecond\n\n## three\nthird"
	cases := []struct {
		name   string
		budget int
	}{
		{name: "the unbounded digest", budget: 0},
		{name: "the recall under the message cap", budget: 300},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orch := countingRecallOrch{recall: recall, count: 3}
			got, items := memoryContext(context.Background(), testLogger(), orch, "deploy", RecallSettings{Tokens: tc.budget}, i18n.English)
			if got != recall {
				t.Fatalf("memoryContext() text = %q, want the recall unchanged", got)
			}
			if items.count == nil || *items.count != 3 {
				t.Fatalf("memoryContext() items = %v, want 3", items.count)
			}
		})
	}
}

func TestMemoryContextCountsZeroWhenNothingIsRecalled(t *testing.T) {
	orch := countingRecallOrch{recall: "", count: 0}
	got, items := memoryContext(context.Background(), testLogger(), orch, "hello", RecallSettings{Tokens: 300}, i18n.English)
	if got != "" {
		t.Fatalf("memoryContext() text = %q, want empty", got)
	}
	if items.count == nil || *items.count != 0 {
		t.Fatalf("memoryContext() items = %v, want 0", items.count)
	}
}

func TestMemoryContextDropsTheCountWhenTheRecallIsCut(t *testing.T) {
	recall := strings.Repeat("remembered fact ", 200)
	orch := countingRecallOrch{recall: recall, count: 4}
	got, items := memoryContext(context.Background(), testLogger(), orch, "deploy", RecallSettings{Tokens: 60}, i18n.English)
	if got == recall {
		t.Fatalf("a budget of 60 tokens did not cut the recall")
	}
	if items.count != nil {
		t.Fatalf("a cut recall reported %d items, want unknown", *items.count)
	}
}

func TestMemoryContextLeavesTheCountUnknownWithoutTheCapability(t *testing.T) {
	recall, items := memoryContext(context.Background(), testLogger(), &memBudgetRecallOrch{recall: "a recall", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}, "deploy", RecallSettings{Tokens: 300}, i18n.English)
	if recall != "a recall" || items.count != nil {
		t.Fatalf("memoryContext() = %q, %v, want the recall with an unknown count", recall, items)
	}
	digest, digestItems := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: "a digest"}, "deploy", RecallSettings{}, i18n.English)
	if digest != "a digest" || digestItems.count != nil {
		t.Fatalf("memoryContext() = %q, %v, want the digest with an unknown count", digest, digestItems)
	}
	empty, emptyItems := memoryContext(context.Background(), testLogger(), &memBudgetRecallOrch{recall: "", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}, "hello", RecallSettings{Tokens: 300}, i18n.English)
	if empty != "" || emptyItems.count != nil {
		t.Fatalf("memoryContext() = %q, %v, want the empty recall with an unknown count", empty, emptyItems)
	}
}

func TestMemoryContextWithoutAnOrchestratorCountsNothing(t *testing.T) {
	got, items := memoryContext(context.Background(), testLogger(), nil, "deploy", RecallSettings{Tokens: 100}, i18n.English)
	if got != "" || items.count == nil || *items.count != 0 {
		t.Fatalf("memoryContext(nil) = %q, %v, want empty with 0 items", got, items)
	}
}

func TestMemoryItemsReachTheMemoryPartOnly(t *testing.T) {
	aff := affordances{log: testLogger(), messages: testMessages()}
	const memoryTokens = (len("## one\nfirst") + 3) / 4
	counted := composeTurnContext("## one\nfirst", nil, aff, "", i18n.English).withMemoryItems(recallItems{count: countOf(2)}).sizes()
	probe := composeTurnContext("## one\nfirst", nil, aff, "", i18n.English).sizes()
	for _, part := range counted {
		if part.Part == contracts.ContextMemory {
			if part.Items == nil || *part.Items != 2 {
				t.Fatalf("memory part items = %v, want 2", part.Items)
			}
			if part.Tokens != memoryTokens {
				t.Fatalf("memory part = %d tokens, want %d", part.Tokens, memoryTokens)
			}
			continue
		}
		if part.Items != nil {
			t.Fatalf("%s part carries items %d, want none", part.Part, *part.Items)
		}
	}
	for _, part := range probe {
		if part.Items != nil {
			t.Fatalf("probe %s part carries items, want unknown", part.Part)
		}
	}
}

func TestRunOneTurnCountsTheMemoryItemsOfThePrompt(t *testing.T) {
	cases := []struct {
		name   string
		orch   memory.Orchestrator
		budget func() (RecallSettings, error)
		want   int
	}{
		{name: "an orchestrator that counts its nodes", orch: countingRecallOrch{recall: "## one\nfirst", count: 3}, want: 3},
		{name: "a message recall under the budget", orch: countingRecallOrch{recall: "## one\nfirst", count: 3}, budget: func() (RecallSettings, error) { return RecallSettings{Tokens: 300}, nil }, want: 3},
		{name: "no orchestrator", orch: nil, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sink := &recordSink{}
			event := contracts.Event{Body: contracts.InputEvent{Text: "hi"}}
			aff := affordances{log: testLogger(), messages: testMessages(), memoryBudget: tc.budget}
			if err := runOneTurn(context.Background(), sink, &captureBackend{reply: "ok"}, tc.orch, event, bodyAs[contracts.InputEvent](event), &turnController{}, nil, aff, nil, i18n.English); err != nil {
				t.Fatalf("turn failed: %v", err)
			}
			memoryPart := memoryPartOf(t, bodyAs[contracts.ReplyEvent](sink.events[len(sink.events)-1]).Injected)
			if memoryPart.Items == nil || *memoryPart.Items != tc.want {
				t.Fatalf("reply memory items = %s, want %d", itemsText(memoryPart.Items), tc.want)
			}
		})
	}
}

func TestContextProbeReportsTheItemsOfThePromptSent(t *testing.T) {
	engine := &ledgerBackend{token: "vendor-1", script: usageScript(1000)}
	aff := deltaAffordances(newContextLedger(true))
	aff.lastTurn = &turnSizes{}
	orch := countingRecallOrch{recall: "## one\nfirst", count: 2}

	runCountedTurn(t, engine, aff, orch)
	sent := memoryPartOf(t, contextSizes(testLogger(), aff, i18n.English))
	if sent.Items == nil || *sent.Items != 2 || sent.Tokens == 0 {
		t.Fatalf("probe after the first turn: tokens = %d, items = %s, want the 2 items of the prompt sent", sent.Tokens, itemsText(sent.Items))
	}

	runCountedTurn(t, engine, aff, orch)
	if contexts := engine.contexts(); contexts[1] != "" {
		t.Fatalf("second turn context = %q, want the unchanged memory omitted", contexts[1])
	}
	omitted := memoryPartOf(t, contextSizes(testLogger(), aff, i18n.English))
	if omitted.Tokens != sent.Tokens || omitted.Items == nil || *omitted.Items != 2 {
		t.Fatalf("probe after an omitted memory: tokens = %d, items = %s, want the full %d tokens and the 2 items the model still holds", omitted.Tokens, itemsText(omitted.Items), sent.Tokens)
	}
}

func runCountedTurn(t *testing.T, engine backend.Backend, aff affordances, orch memory.Orchestrator) {
	t.Helper()
	event := contracts.Event{SessionIncarnation: "inc-1", Body: contracts.InputEvent{Text: "hello"}}
	if err := runOneTurn(context.Background(), &recordSink{}, engine, orch, event, bodyAs[contracts.InputEvent](event), &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
}

func memoryPartOf(t *testing.T, parts []contracts.InjectedPart) contracts.InjectedPart {
	t.Helper()
	for _, part := range parts {
		if part.Part == contracts.ContextMemory {
			return part
		}
	}
	t.Fatal("no memory part")
	return contracts.InjectedPart{}
}

func itemsText(items *int) string {
	if items == nil {
		return "nil"
	}
	return strconv.Itoa(*items)
}

func TestRecalledItemsCarryTheKeyOfEachMemory(t *testing.T) {
	nodes := []memory.Node{{Key: "agents/a"}, {Key: "projects/b"}}
	got := recalledItems(testLogger(), nodes)
	if got.count == nil || *got.count != 2 {
		t.Fatalf("recalledItems() count = %v, want 2", got.count)
	}
	if !slices.Equal(got.keys, []string{"agents/a", "projects/b"}) {
		t.Fatalf("recalledItems() keys = %v, want the keys of both memories", got.keys)
	}
	part := composeTurnContext("## one\nfirst", nil, affordances{log: testLogger(), messages: testMessages()}, "", i18n.English).withMemoryItems(got).sizesWithKeys()
	for _, sized := range part {
		if sized.Part == contracts.ContextMemory && !slices.Equal(sized.Keys, []string{"agents/a", "projects/b"}) {
			t.Fatalf("memory part keys = %v, want both keys", sized.Keys)
		}
	}
}

func TestRecalledItemsSendTheCountWithoutKeysWhenKeysAreNotUnique(t *testing.T) {
	for _, nodes := range [][]memory.Node{
		{{Key: "agents/a"}, {Key: "agents/a"}},
		{{Key: "agents/a"}, {Key: ""}},
	} {
		got := recalledItems(testLogger(), nodes)
		if got.count == nil || *got.count != 2 {
			t.Fatalf("recalledItems(%v) count = %v, want 2", nodes, got.count)
		}
		if got.keys != nil {
			t.Fatalf("recalledItems(%v) keys = %v, want none", nodes, got.keys)
		}
	}
}

func TestProbeSizesNeverCarryRecallKeys(t *testing.T) {
	items := recalledItems(testLogger(), []memory.Node{{Key: "agents/a"}})
	for _, sized := range composeTurnContext("## one\nfirst", nil, affordances{log: testLogger(), messages: testMessages()}, "", i18n.English).withMemoryItems(items).sizes() {
		if sized.Keys != nil {
			t.Fatalf("%s part of the probe carries keys %v", sized.Part, sized.Keys)
		}
	}
}
