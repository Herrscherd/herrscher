package bridge

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type memBudgetDigestOrch struct {
	digest string
}

func (o memBudgetDigestOrch) Context(context.Context) string { return o.digest }
func (o memBudgetDigestOrch) Observe(context.Context, contracts.Prompt, string) error {
	return nil
}
func (o memBudgetDigestOrch) Consolidate(context.Context) error { return nil }
func (o memBudgetDigestOrch) Close() error                      { return nil }

type memBudgetRecallOrch struct {
	memBudgetDigestOrch
	recall     string
	gotMessage string
	gotCap     int
}

func (o *memBudgetRecallOrch) ContextFor(_ context.Context, message string, maxTokens int) string {
	o.gotMessage = message
	o.gotCap = maxTokens
	return o.recall
}

func TestMemoryContextKeepsTheDigestWhenTheBudgetIsOff(t *testing.T) {
	digest := strings.Repeat("remembered fact\n", 40)
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 0)
	if got != digest {
		t.Fatalf("a zero memory budget must keep the whole digest, got %d bytes", len(got))
	}
}

func TestMemoryContextAsksForTheRecallOfTheMessageUnderTheCap(t *testing.T) {
	orch := &memBudgetRecallOrch{recall: "recall for the deploy", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got := memoryContext(context.Background(), orch, "deploy the api", 300)
	if orch.gotMessage != "deploy the api" || orch.gotCap != 300 {
		t.Fatalf("ContextFor received message %q and cap %d", orch.gotMessage, orch.gotCap)
	}
	if got != "recall for the deploy" {
		t.Fatalf("memory context = %q, want the recall of the message", got)
	}
}

func TestMemoryContextCapsAnOverlongRecallOfTheMessage(t *testing.T) {
	orch := &memBudgetRecallOrch{recall: "first line\nsecond line that runs well past the cap", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got := memoryContext(context.Background(), orch, "deploy", 4)
	if got != "first line" {
		t.Fatalf("a recall over the cap must be cut at a line, got %q", got)
	}
}

func TestMemoryContextCutsTheDigestWhenTheOrchestratorHasNoMessageRecall(t *testing.T) {
	digest := "first line\nsecond line that runs well past the cap"
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 4)
	if got != "first line" {
		t.Fatalf("a digest over the cap must be cut at a line, got %q", got)
	}
	if contextwindow.EstimateTokens(got) > 4 {
		t.Fatalf("the cut digest takes %d tokens, cap is 4", contextwindow.EstimateTokens(got))
	}
}

func TestMemoryContextIsEmptyWithoutOrchestrator(t *testing.T) {
	if got := memoryContext(context.Background(), nil, "deploy", 100); got != "" {
		t.Fatalf("no orchestrator must give no memory, got %q", got)
	}
}

func TestMemoryBudgetRefusalIsOnlyForAMalformedMemoryFile(t *testing.T) {
	if got := budgetRefusal(nil, nil); got != nil {
		t.Fatalf("no error must not refuse, got %v", got)
	}
	if got := budgetRefusal(nil, errors.New("transient")); got != nil {
		t.Fatalf("an ordinary read error must not refuse the turn, got %v", got)
	}
	broken := &agent.MemoryBudgetError{Name: "alpha", Err: errors.New("bad")}
	if got := budgetRefusal(nil, broken); got != broken {
		t.Fatalf("a malformed memory budget must refuse the turn, got %v", got)
	}
}

func TestSkillsBudgetRefusalComesFirst(t *testing.T) {
	skillBroken := &agent.SkillsBudgetError{Name: "alpha", Err: errors.New("bad")}
	memoryBroken := &agent.MemoryBudgetError{Name: "alpha", Err: errors.New("bad")}
	if got := budgetRefusal(skillBroken, memoryBroken); got != skillBroken {
		t.Fatalf("the skills refusal must be reported first, got %v", got)
	}
}

func TestMemoryBudgetRefusalNamesTheAgentInEachLanguage(t *testing.T) {
	refusal := &agent.MemoryBudgetError{Name: "alpha", Err: errors.New("bad")}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "The memory budget of agent alpha cannot be read"},
		{lang: i18n.French, want: "Le budget de mémoire de l'agent alpha est illisible"},
	}
	for _, tc := range cases {
		got := budgetRefusalText(refusal, newBridgeMessages(), tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s refusal must contain %q, got %q", tc.lang, tc.want, got)
		}
	}
}

func TestMemoryBudgetRefusalForADanglingDirectoryNamesNoPath(t *testing.T) {
	refusal := &agent.MemoryBudgetError{Name: "alpha", Directory: true, Err: &fs.PathError{Op: "stat", Path: "/srv/herrscher/agents/alpha", Err: fs.ErrNotExist}}
	got := budgetRefusalText(refusal, newBridgeMessages(), i18n.English)
	if strings.Contains(got, "/srv/herrscher") {
		t.Fatalf("the refusal must not carry the path, got %q", got)
	}
	if !strings.Contains(got, "The directory of agent alpha cannot be read") {
		t.Fatalf("refusal = %q", got)
	}
}

func TestAgentMemoryBudgetIsOffWithoutAnAgent(t *testing.T) {
	got, err := AgentMemoryBudget(t.TempDir(), "")
	if err != nil || got != 0 {
		t.Fatalf("no agent must mean no budget, got %d, %v", got, err)
	}
}
