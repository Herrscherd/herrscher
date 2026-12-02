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
	"github.com/Herrscherd/herrscher/core/eventwire"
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
	asked      bool
	gotMessage string
	gotCap     int
}

func (o *memBudgetRecallOrch) ContextFor(_ context.Context, message string, maxTokens int) string {
	o.asked = true
	o.gotMessage = message
	o.gotCap = maxTokens
	return o.recall
}

func TestMemoryContextKeepsTheDigestWhenTheBudgetIsOff(t *testing.T) {
	digest := strings.Repeat("remembered fact\n", 40)
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 0, i18n.English)
	if got != digest {
		t.Fatalf("a zero memory budget must keep the whole digest, got %d bytes", len(got))
	}
}

func TestMemoryContextAsksForTheRecallOfTheMessageUnderTheCap(t *testing.T) {
	orch := &memBudgetRecallOrch{recall: "recall for the deploy", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got := memoryContext(context.Background(), orch, "deploy the api", 300, i18n.English)
	if orch.gotMessage != "deploy the api" || orch.gotCap != 300 {
		t.Fatalf("ContextFor received message %q and cap %d", orch.gotMessage, orch.gotCap)
	}
	if got != "recall for the deploy" {
		t.Fatalf("memory context = %q, want the recall of the message", got)
	}
}

func TestMemoryContextNeverAsksForARecallWithoutAPositiveCap(t *testing.T) {
	for _, budget := range []int{0, -1} {
		orch := &memBudgetRecallOrch{recall: "recall", memBudgetDigestOrch: memBudgetDigestOrch{digest: "digest"}}
		got := memoryContext(context.Background(), orch, "deploy", budget, i18n.English)
		if orch.asked {
			t.Fatalf("ContextFor must not be called with cap %d, got cap %d", budget, orch.gotCap)
		}
		if got != "digest" {
			t.Fatalf("with cap %d the digest must be kept, got %q", budget, got)
		}
	}
}

func TestMemoryContextCapsAnOverlongRecallOfTheMessage(t *testing.T) {
	orch := &memBudgetRecallOrch{recall: "first line\n" + strings.Repeat("second line ", 40), memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got := memoryContext(context.Background(), orch, "deploy", 60, i18n.English)
	if !strings.HasPrefix(got, "first line\n") {
		t.Fatalf("a recall over the cap must keep its first line, got %q", got)
	}
	if contextwindow.EstimateTokens(got) > 60 {
		t.Fatalf("the capped recall takes %d tokens, cap is 60", contextwindow.EstimateTokens(got))
	}
}

func TestMemoryContextCutsTheDigestWhenTheOrchestratorHasNoMessageRecall(t *testing.T) {
	digest := "first line\n" + strings.Repeat("second line ", 40)
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 60, i18n.English)
	if !strings.HasPrefix(got, "first line\n") || strings.Contains(got, "second line second line second line second line second line second line second line") {
		t.Fatalf("a digest over the cap must be cut, got %q", got)
	}
	if contextwindow.EstimateTokens(got) > 60 {
		t.Fatalf("the cut digest takes %d tokens, cap is 60", contextwindow.EstimateTokens(got))
	}
}

func TestMemoryContextNoticesACutRecallInEachLanguage(t *testing.T) {
	digest := strings.Repeat("remembered fact\n", 40)
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "is cut to 60 tokens by the memory budget"},
		{lang: i18n.French, want: "est coupé à 60 jetons par le budget de mémoire"},
	}
	for _, tc := range cases {
		got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 60, tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s cut recall must carry the notice %q, got %q", tc.lang, tc.want, got)
		}
	}
}

func TestMemoryContextAddsNoNoticeWhenTheRecallFits(t *testing.T) {
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: "short digest"}, "deploy", 60, i18n.English)
	if got != "short digest" {
		t.Fatalf("a digest that fits must pass untouched, got %q", got)
	}
}

func TestMemoryContextNoticeStaysWithinTheCap(t *testing.T) {
	digest := strings.Repeat("remembered fact ", 300)
	got := memoryContext(context.Background(), memBudgetDigestOrch{digest: digest}, "deploy", 100, i18n.English)
	if contextwindow.EstimateTokens(got) > 100 {
		t.Fatalf("the cut recall with its notice takes %d tokens, cap is 100", contextwindow.EstimateTokens(got))
	}
	if !strings.Contains(got, "is cut to 100 tokens") {
		t.Fatalf("the cut recall must end with its notice, got %q", got)
	}
}

func TestMemoryContextIsEmptyWithoutOrchestrator(t *testing.T) {
	if got := memoryContext(context.Background(), nil, "deploy", 100, i18n.English); got != "" {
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

type memRecordBackend struct {
	calls    int
	contexts []string
}

func (b *memRecordBackend) Respond(_ context.Context, prompt contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	b.calls++
	b.contexts = append(b.contexts, prompt.Context)
	return "ok", nil
}

func (b *memRecordBackend) Close() error { return nil }

func TestRunOneTurnRefusesAMalformedMemoryBudgetBeforeTheBackend(t *testing.T) {
	backend := &memRecordBackend{}
	sink := &recordSink{}
	broken := &agent.MemoryBudgetError{Name: "alpha", Err: errors.New("bad")}
	aff := affordances{skillMessages: newBridgeMessages(), memoryBudget: func() (int, error) { return 0, broken }}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	if err := runOneTurn(context.Background(), sink, backend, stubMemory{recall: "MEM"}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("a refused turn must not fail the hub, got %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", backend.calls)
	}
	reply, ok := lastReply(sink)
	if !ok {
		t.Fatalf("the refusal must be replied to the operator, got events %+v", sink.events)
	}
	if !strings.Contains(reply.Text, "The memory budget of agent alpha cannot be read") {
		t.Fatalf("refusal = %q", reply.Text)
	}
	if reply.Outcome != contracts.TurnFailed || !reply.Done {
		t.Fatalf("the refusal must end the turn as failed, got outcome %q done %v", reply.Outcome, reply.Done)
	}
}

func TestRunOneTurnSendsTheNoticeOfACutRecall(t *testing.T) {
	backend := &memRecordBackend{}
	aff := affordances{ledger: newContextLedger(false), memoryBudget: func() (int, error) { return 60, nil }}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	recall := strings.Repeat("remembered fact ", 100)
	if err := runOneTurn(context.Background(), &recordSink{}, backend, stubMemory{recall: recall}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	if backend.calls != 1 {
		t.Fatalf("the turn must reach the backend once, got %d calls", backend.calls)
	}
	if !strings.Contains(backend.contexts[0], "is cut to 60 tokens by the memory budget") {
		t.Fatalf("the prompt must carry the notice of the cut recall, got %q", backend.contexts[0])
	}
}

func lastReply(sink *recordSink) (contracts.Event, bool) {
	for i := len(sink.events) - 1; i >= 0; i-- {
		if sink.events[i].T == eventwire.EventReply {
			return sink.events[i], true
		}
	}
	return contracts.Event{}, false
}
