package bridge

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

type limitedRecallOrch struct {
	countingRecallOrch

	calls *int
	seen  *memory.RecallLimit
}

func (o limitedRecallOrch) ContextForWithin(_ context.Context, _ string, limit memory.RecallLimit) (string, []memory.Node) {
	*o.calls++
	*o.seen = limit
	return o.recall, make([]memory.Node, o.count)
}

func hostRecall(settings RecallSettings) func() (RecallSettings, error) {
	return func() (RecallSettings, error) { return settings, nil }
}

func TestRecallReaderReadsTheHostSettings(t *testing.T) {
	read := Budgets{Recall: hostRecall(RecallSettings{Items: 5, Tokens: 300})}.recallReader(testMessages())
	got, err := read()
	if err != nil || got != (RecallSettings{Items: 5, Tokens: 300}) {
		t.Fatalf("the host settings must be read as set, got %+v, %v", got, err)
	}
}

func TestRecallReaderReadsNothingWhenNothingIsSet(t *testing.T) {
	read := Budgets{Agent: "", Recall: hostRecall(RecallSettings{})}.recallReader(testMessages())
	got, err := read()
	if err != nil || got != (RecallSettings{}) {
		t.Fatalf("no setting must read as no limit, got %+v, %v", got, err)
	}
}

func TestRecallReaderIsNilWithoutAnySource(t *testing.T) {
	if read := (Budgets{Agent: "ada"}).recallReader(testMessages()); read != nil {
		t.Fatal("a budget with no memory source must leave recall unbounded")
	}
}

func TestRecallReaderLetsTheAgentBudgetOverrideTheHostTokens(t *testing.T) {
	budgets := Budgets{
		Agent:  "ada",
		Memory: func() (int, error) { return 400, nil },
		Recall: hostRecall(RecallSettings{Items: 3, Tokens: 300}),
	}
	got, err := budgets.recallReader(testMessages())()
	if err != nil || got != (RecallSettings{Items: 3, Tokens: 400}) {
		t.Fatalf("the agent budget must win on tokens and the host keep the items, got %+v, %v", got, err)
	}
}

func TestRecallReaderFallsBackToTheHostTokensWhenTheAgentHasNone(t *testing.T) {
	budgets := Budgets{
		Agent:  "ada",
		Memory: func() (int, error) { return 0, nil },
		Recall: hostRecall(RecallSettings{Items: 3, Tokens: 300}),
	}
	got, err := budgets.recallReader(testMessages())()
	if err != nil || got != (RecallSettings{Items: 3, Tokens: 300}) {
		t.Fatalf("an unset agent budget must leave the host tokens, got %+v, %v", got, err)
	}
}

func TestRecallReaderHostOnlyWorksWithoutAgent(t *testing.T) {
	read := Budgets{Recall: hostRecall(RecallSettings{Tokens: 300})}.recallReader(testMessages())
	got, err := read()
	if err != nil || got.Tokens != 300 {
		t.Fatalf("a session without agent must get the host tokens, got %+v, %v", got, err)
	}
}

func TestRecallReaderRefusesAHostBudgetUnderTheNoticeFloor(t *testing.T) {
	below := testMemoryFloor() - 1
	_, err := Budgets{Recall: hostRecall(RecallSettings{Tokens: below})}.recallReader(testMessages())()
	if err == nil || budgetRefusal(nil, err) == nil {
		t.Fatalf("a host budget of %d under the notice must refuse the turn, got %v", below, err)
	}
	text := budgetRefusalText(err, testMessages(), i18n.English)
	want := "--budget-tokens=" + strconv.Itoa(testMemoryFloor())
	if !strings.Contains(text, want) {
		t.Fatalf("the refusal must name the command and the minimum, want %q in %q", want, text)
	}
}

func TestRecallReaderNamesAnUnreadableHostFile(t *testing.T) {
	const path = "/state/memory-recall-settings.json"
	read := Budgets{Recall: func() (RecallSettings, error) {
		return RecallSettings{}, &RecallFileError{Path: path, Err: errors.New("unexpected field")}
	}}.recallReader(testMessages())
	_, err := read()
	if budgetRefusal(nil, err) == nil {
		t.Fatalf("an unreadable host file must refuse the turn, got %v", err)
	}
	if file, ok := errors.AsType[*RecallFileError](err); !ok || file.Path != path {
		t.Fatalf("the error must carry the file, got %v", err)
	}
	if text := budgetRefusalText(err, testMessages(), i18n.English); !strings.Contains(text, path) {
		t.Fatalf("the refusal must name the file, got %q", text)
	}
}

func TestRecallReaderWrapsAnUnnamedHostError(t *testing.T) {
	read := Budgets{Recall: func() (RecallSettings, error) { return RecallSettings{}, errors.New("broken") }}.recallReader(testMessages())
	_, err := read()
	if file, ok := errors.AsType[*RecallFileError](err); !ok || file.Err.Error() != "broken" {
		t.Fatalf("a host read error must surface as a recall file error, got %v", err)
	}
}

func TestRecallFloorIsTheNoticeFloor(t *testing.T) {
	if got := RecallFloor(); got != testMemoryFloor() {
		t.Fatalf("RecallFloor() = %d, want %d", got, testMemoryFloor())
	}
}

func TestMemoryContextLimitsItemsAndTokensWhenTheOrchestratorCanLimit(t *testing.T) {
	calls := 0
	var seen memory.RecallLimit
	orch := limitedRecallOrch{countingRecallOrch: countingRecallOrch{recall: "## one\nfirst", count: 2}, calls: &calls, seen: &seen}
	got, items := memoryContext(context.Background(), testLogger(), orch, "deploy", RecallSettings{Items: 2, Tokens: 50}, i18n.English)
	if calls != 1 || seen != (memory.RecallLimit{Items: 2, Tokens: 50}) {
		t.Fatalf("ContextForWithin got %d calls with %+v, want one call with items 2 and tokens 50", calls, seen)
	}
	if got != "## one\nfirst" || items.count == nil || *items.count != 2 {
		t.Fatalf("memoryContext() = %q with %v items, want the recall and 2 items", got, items.count)
	}
}

func TestMemoryContextWithoutAnyLimitKeepsTheCurrentRecall(t *testing.T) {
	calls := 0
	var seen memory.RecallLimit
	orch := limitedRecallOrch{countingRecallOrch: countingRecallOrch{recall: "## one\nfirst", count: 2}, calls: &calls, seen: &seen}
	if got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", RecallSettings{}, i18n.English); got != "## one\nfirst" {
		t.Fatalf("memoryContext() = %q, want the unlimited recall", got)
	}
	if calls != 0 {
		t.Fatalf("no setting must not call ContextForWithin, got %d calls", calls)
	}
}

func TestMemoryContextWithItemsOnlyKeepsTheFixedDigestWhenTheOrchestratorCannotLimit(t *testing.T) {
	orch := countingRecallOrch{recall: "## one\nfirst", count: 2}
	got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", RecallSettings{Items: 2}, i18n.English)
	if got != "## one\nfirst" {
		t.Fatalf("memoryContext() = %q, want the fixed digest unchanged", got)
	}
}
