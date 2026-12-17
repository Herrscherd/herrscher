package bridge

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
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
	got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", 0, i18n.English)
	if got != digest {
		t.Fatalf("a zero memory budget must keep the whole digest, got %d bytes", len(got))
	}
}

func TestMemoryContextAsksForTheRecallOfTheMessageUnderTheCap(t *testing.T) {
	orch := &memBudgetRecallOrch{recall: "recall for the deploy", memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy the api", 300, i18n.English)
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
		got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", budget, i18n.English)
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
	got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", 120, i18n.English)
	if !strings.HasPrefix(got, "first line\n") {
		t.Fatalf("a recall over the cap must keep its first line, got %q", got)
	}
	if (len(got)+3)/4 > 120 {
		t.Fatalf("the capped recall takes %d tokens, cap is 120", (len(got)+3)/4)
	}
}

func TestMemoryContextCutsTheDigestWhenTheOrchestratorHasNoMessageRecall(t *testing.T) {
	digest := "first line\n" + strings.Repeat("second line ", 40)
	got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", 120, i18n.English)
	if !strings.HasPrefix(got, "first line\n") || strings.Contains(got, "second line second line second line second line second line second line second line") {
		t.Fatalf("a digest over the cap must be cut, got %q", got)
	}
	if (len(got)+3)/4 > 120 {
		t.Fatalf("the cut digest takes %d tokens, cap is 120", (len(got)+3)/4)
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
		got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", 60, tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s cut recall must carry the notice %q, got %q", tc.lang, tc.want, got)
		}
	}
}

func TestMemoryContextCutNoticeNamesTheRouteToTheRestInEachLanguage(t *testing.T) {
	digest := strings.Repeat("remembered fact\n", 40)
	cases := []struct {
		lang  i18n.Language
		route string
	}{
		{lang: i18n.English, route: "herrscher memory search --text <query>"},
		{lang: i18n.English, route: "herrscher memory locate --key <key> --json"},
		{lang: i18n.French, route: "herrscher memory search --text <requête>"},
		{lang: i18n.French, route: "herrscher memory locate --key <clé> --json"},
	}
	for _, tc := range cases {
		got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", 60, tc.lang)
		if !strings.Contains(got, tc.route) {
			t.Fatalf("%s cut notice must name the route %q, got %q", tc.lang, tc.route, got)
		}
	}
}

func TestMemoryContextAddsNoNoticeWhenTheRecallFits(t *testing.T) {
	got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: "short digest"}, "deploy", 60, i18n.English)
	if got != "short digest" {
		t.Fatalf("a digest that fits must pass untouched, got %q", got)
	}
}

func TestMemoryContextNoticeStaysWithinTheCap(t *testing.T) {
	digest := strings.Repeat("remembered fact\n", 300)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		for _, limit := range []int{100, testMemoryFloor()} {
			got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", limit, lang)
			if tokens := (len(got) + 3) / 4; tokens > limit {
				t.Fatalf("language %v: the cut recall with its notice takes %d tokens, cap is %d", lang, tokens, limit)
			}
			if !strings.Contains(got, strconv.Itoa(limit)) {
				t.Fatalf("language %v: the cut recall must end with its notice naming the cap %d, got %q", lang, limit, got)
			}
		}
	}
}

func TestMemoryContextCutOfAFlatRecallStaysWithinTheCapAtEveryBreak(t *testing.T) {
	limit := testMemoryFloor() + 20
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		keptBody := false
		for breakAt := 0; breakAt <= 4*limit+8; breakAt++ {
			digest := strings.Repeat("a", breakAt) + "\n" + strings.Repeat("b", 4*limit+8)
			got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", limit, lang)
			if tokens := (len(got) + 3) / 4; tokens > limit {
				t.Fatalf("language %v: a line break after %d bytes leaves %d tokens with its notice, cap is %d: %q", lang, breakAt, tokens, limit, got)
			}
			keptBody = keptBody || strings.HasPrefix(got, "aaa")
		}
		if !keptBody {
			t.Fatalf("language %v: no break kept a line of the recall, the sweep never reaches the cut", lang)
		}
	}
}

func TestMemoryNoticeFloorIsTheLongestNoticeOfTheCatalog(t *testing.T) {
	floor := testMemoryFloor()
	messages := newBridgeMessages(testLogger())
	for _, lang := range i18n.Languages() {
		if tokens := (len(renderMemoryNotice(messages, lang, floor)) + 3) / 4; tokens > floor {
			t.Fatalf("language %v: the notice takes %d tokens at the floor %d", lang, tokens, floor)
		}
	}
	allFit := true
	for _, lang := range i18n.Languages() {
		if (len(renderMemoryNotice(messages, lang, floor-1))+3)/4 > floor-1 {
			allFit = false
		}
	}
	if allFit {
		t.Fatalf("the floor %d is not the smallest cap the notice fits in", floor)
	}
}

func writeAgentMemoryBudget(t *testing.T, agentsRoot, name, content string) {
	t.Helper()
	dir := filepath.Join(agentsRoot, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "memory-budget"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNoticeFloorMovesWithALongerNoticeInOneLanguage(t *testing.T) {
	longer := func(lang i18n.Language, tokens int) string {
		notice := testNoticeRender()(lang, tokens)
		if lang == i18n.French {
			notice += strings.Repeat(" mot de plus", 10)
		}
		return notice
	}
	base := testMemoryFloor()
	if moved := noticeFloor(longer); moved <= base {
		t.Fatalf("a longer French notice must raise the floor above %d, got %d", base, moved)
	}
}

func TestFramedRecallAtTheNoticeFloorKeepsTheBlockWithinTheCap(t *testing.T) {
	floor := testMemoryFloor()
	framed := "<memory>\n" + strings.Repeat("remembered fact\n", 40) + "</memory>"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		orch := &memBudgetRecallOrch{recall: framed, memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
		got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", floor, lang)
		if tokens := (len(got) + 3) / 4; tokens > floor {
			t.Fatalf("language %v: the framed block takes %d tokens at the floor %d: %q", lang, tokens, floor, got)
		}
		if !strings.Contains(got, "is cut to") && !strings.Contains(got, "est coupé") {
			t.Fatalf("language %v: the cut framed block must keep its notice, got %q", lang, got)
		}
	}
}

func TestAgentMemoryBudgetBelowTheNoticeFloorIsRefused(t *testing.T) {
	agentsRoot := t.TempDir()
	below := testMemoryFloor() - 1
	writeAgentMemoryBudget(t, agentsRoot, "ada", `{"recallTokens": `+strconv.Itoa(below)+`}`)
	got, err := AgentMemoryBudget(testLogger(), agentsRoot, "ada")
	if err == nil {
		t.Fatalf("a cap of %d must be refused, got %d", below, got)
	}
	if budgetRefusal(nil, err) == nil {
		t.Fatalf("a cap under the notice must refuse the turn, got %v", err)
	}
	for lang, want := range map[i18n.Language]string{
		i18n.English: "raise recalltokens in its memory-budget file to at least " + strconv.Itoa(testMemoryFloor()),
		i18n.French:  "augmente recalltokens dans son fichier memory-budget à au moins " + strconv.Itoa(testMemoryFloor()),
	} {
		if text := budgetRefusalText(err, newBridgeMessages(testLogger()), lang); !strings.Contains(strings.ToLower(text), want) {
			t.Fatalf("language %v: the refusal must name the file and the minimum, want %q in %q", lang, want, text)
		}
	}
}

func TestAgentMemoryBudgetAtTheNoticeFloorFitsTheBlock(t *testing.T) {
	agentsRoot := t.TempDir()
	floor := testMemoryFloor()
	writeAgentMemoryBudget(t, agentsRoot, "ada", `{"recallTokens": `+strconv.Itoa(floor)+`}`)
	got, err := AgentMemoryBudget(testLogger(), agentsRoot, "ada")
	if err != nil || got != floor {
		t.Fatalf("a cap at the floor must be accepted, got %d, %v", got, err)
	}
	digest := strings.Repeat("remembered fact ", 300)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		block, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", got, lang)
		if tokens := (len(block) + 3) / 4; tokens > floor {
			t.Fatalf("language %v: the block takes %d tokens at the floor %d", lang, tokens, floor)
		}
	}
}

func TestMemoryContextKeepsTheClosingTagOfACutFramedRecall(t *testing.T) {
	framed := "<memory>\n" + strings.Repeat("remembered fact\n", 40) + "</memory>"
	orch := &memBudgetRecallOrch{recall: framed, memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", 120, i18n.English)
	if !strings.HasSuffix(got, "\n</memory>") {
		t.Fatalf("a cut framed recall must keep its closing tag last, got %q", got)
	}
	notice := strings.Index(got, "is cut to 120 tokens")
	if notice < 0 || notice > strings.LastIndex(got, "</memory>") {
		t.Fatalf("the notice must sit inside the frame, before the closing tag, got %q", got)
	}
	if !strings.HasPrefix(got, "<memory>\n") {
		t.Fatalf("a cut framed recall must keep its opening tag, got %q", got)
	}
	if (len(got)+3)/4 > 120 {
		t.Fatalf("the cut framed recall takes %d tokens, cap is 120", (len(got)+3)/4)
	}
}

func TestMemoryContextPassesAFittingFramedRecallByteForByte(t *testing.T) {
	framed := "<memory>\nremembered fact\n</memory>"
	orch := &memBudgetRecallOrch{recall: framed, memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
	if got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", 300, i18n.English); got != framed {
		t.Fatalf("a framed recall that fits must pass byte for byte, got %q", got)
	}
}

func TestMemoryContextInjectsNothingWhenTheTargetedRecallIsEmpty(t *testing.T) {
	orch := &drainingRecallOrch{targeted: ""}
	if got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", 60, i18n.English); got != "" {
		t.Fatalf("an empty targeted recall must inject nothing, got %q", got)
	}
	if orch.contextCalls != 0 {
		t.Fatalf("an empty targeted recall must not fall back to Context, got %d calls", orch.contextCalls)
	}
}

func TestMemoryContextIsEmptyWithoutOrchestrator(t *testing.T) {
	if got, _ := memoryContext(context.Background(), testLogger(), nil, "deploy", 100, i18n.English); got != "" {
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
	broken := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Err: errors.New("bad")}
	if got := budgetRefusal(nil, broken); !errors.Is(got, broken) {
		t.Fatalf("a malformed memory budget must refuse the turn, got %v", got)
	}
}

func TestSkillsBudgetRefusalComesFirst(t *testing.T) {
	skillBroken := &agent.BudgetError{Kind: agent.BudgetSkills, Name: "alpha", Err: errors.New("bad")}
	memoryBroken := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Err: errors.New("bad")}
	if got := budgetRefusal(skillBroken, memoryBroken); !errors.Is(got, skillBroken) {
		t.Fatalf("the skills refusal must be reported first, got %v", got)
	}
}

func TestMemoryBudgetRefusalNamesTheAgentInEachLanguage(t *testing.T) {
	refusal := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Err: errors.New("bad")}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "The memory budget of agent alpha cannot be read"},
		{lang: i18n.French, want: "Le budget de mémoire de l'agent alpha est illisible"},
	}
	for _, tc := range cases {
		got := budgetRefusalText(refusal, newBridgeMessages(testLogger()), tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s refusal must contain %q, got %q", tc.lang, tc.want, got)
		}
	}
}

func TestMemoryBudgetRefusalForADanglingDirectoryNamesNoPath(t *testing.T) {
	refusal := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Directory: true, Err: &fs.PathError{Op: "stat", Path: "/srv/herrscher/agents/alpha", Err: fs.ErrNotExist}}
	got := budgetRefusalText(refusal, newBridgeMessages(testLogger()), i18n.English)
	if strings.Contains(got, "/srv/herrscher") {
		t.Fatalf("the refusal must not carry the path, got %q", got)
	}
	if !strings.Contains(got, "The memory budget directory of agent alpha cannot be read") {
		t.Fatalf("refusal = %q", got)
	}
}

func TestAgentMemoryBudgetIsOffWithoutAnAgent(t *testing.T) {
	got, err := AgentMemoryBudget(testLogger(), t.TempDir(), "")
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

func TestAgentMemoryBudgetInvalidNameRefusesTheTurn(t *testing.T) {
	_, err := AgentMemoryBudget(testLogger(), t.TempDir(), "../escape")
	if err == nil {
		t.Fatal("an invalid agent name must be an error, not a silent zero budget")
	}
	if budgetRefusal(nil, err) == nil {
		t.Fatalf("an unreadable memory budget must refuse the turn, got %v", err)
	}
	for lang, want := range map[i18n.Language]string{
		i18n.English: "The memory budget cannot be read",
		i18n.French:  "Le budget de mémoire ne peut pas être lu",
	} {
		if got := budgetRefusalText(err, newBridgeMessages(testLogger()), lang); !strings.Contains(got, want) {
			t.Fatalf("%s refusal must contain %q, got %q", lang, want, got)
		}
	}
}

func TestAgentSkillBudgetInvalidNameRefusesTheTurn(t *testing.T) {
	_, err := AgentSkillBudget(t.TempDir(), "../escape")
	if err == nil {
		t.Fatal("an invalid agent name must be an error, not a silent unbounded budget")
	}
	if budgetRefusal(err, nil) == nil {
		t.Fatalf("an unreadable skills budget must refuse the turn, got %v", err)
	}
	for lang, want := range map[i18n.Language]string{
		i18n.English: "The skills budget cannot be read",
		i18n.French:  "Le budget des compétences ne peut pas être lu",
	} {
		if got := budgetRefusalText(err, newBridgeMessages(testLogger()), lang); !strings.Contains(got, want) {
			t.Fatalf("%s refusal must contain %q, got %q", lang, want, got)
		}
	}
}

func TestRunOneTurnRefusesAnUnreadableMemoryBudgetBeforeTheBackend(t *testing.T) {
	backend := &memRecordBackend{}
	sink := &recordSink{}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), memoryBudget: AgentMemoryBudgetReader(testLogger(), t.TempDir(), "../escape")}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	if err := runOneTurn(context.Background(), sink, backend, stubMemory{recall: "MEM"}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("a refused turn must not fail the hub, got %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", backend.calls)
	}
	reply, ok := lastReply(sink)
	if !ok || !strings.Contains(reply.Text, "The memory budget cannot be read") {
		t.Fatalf("the unreadable budget must be named to the operator, got %+v", sink.events)
	}
	if reply.Outcome != contracts.TurnFailed {
		t.Fatalf("the refusal must end the turn as failed, got outcome %q", reply.Outcome)
	}
}

func TestRunOneTurnRefusesAMalformedMemoryBudgetBeforeTheBackend(t *testing.T) {
	backend := &memRecordBackend{}
	sink := &recordSink{}
	broken := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Err: errors.New("bad")}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), memoryBudget: func() (int, error) { return 0, broken }}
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
	aff := affordances{log: testLogger(), ledger: newContextLedger(false), memoryBudget: func() (int, error) { return 60, nil }}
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

func TestRunOneTurnRefusalDoesNotSettleTheScopePin(t *testing.T) {
	broken := &agent.BudgetError{Kind: agent.BudgetMemory, Name: "alpha", Err: errors.New("bad")}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), memoryBudget: func() (int, error) { return 0, broken }}
	assertRefusalLeavesThePinOpen(t, aff)
}

func TestRunOneTurnSkillsRefusalDoesNotSettleTheScopePin(t *testing.T) {
	broken := &agent.BudgetError{Kind: agent.BudgetSkills, Name: "alpha", Err: errors.New("bad")}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), skillErr: broken}
	assertRefusalLeavesThePinOpen(t, aff)
}

func assertRefusalLeavesThePinOpen(t *testing.T, aff affordances) {
	t.Helper()
	resolver := &fixedResolver{answer: "neublox"}
	orch := &scopedOrch{Orchestrator: stubMemory{recall: "MEM"}}
	pin := &scopePin{resolve: resolver, current: "herrscher", agent: "tui", orch: orch}
	backend := &memRecordBackend{}
	event := contracts.Event{T: eventwire.EventInput, Text: "je bosse sur neublox"}
	if err := runOneTurn(context.Background(), &recordSink{}, backend, orch, event, &turnController{}, nil, aff, pin, i18n.English); err != nil {
		t.Fatalf("a refused turn must not fail the hub, got %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", backend.calls)
	}
	if pin.settled {
		t.Fatal("a refused turn must leave the scope question open for the next accepted turn")
	}
	if resolver.asked != 0 {
		t.Fatalf("a refused turn must not resolve the scope, asked %d times", resolver.asked)
	}
	if orch.got.Project != "" || orch.got.Agent != "" {
		t.Fatalf("a refused turn must not re-root the memory, got %+v", orch.got)
	}
}

func TestRunOneTurnReportsTheCappedMemorySize(t *testing.T) {
	sink := &recordSink{}
	aff := affordances{log: testLogger(), ledger: newContextLedger(false), memoryBudget: func() (int, error) { return 120, nil }}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	recall := strings.Repeat("remembered fact ", 100)
	if err := runOneTurn(context.Background(), sink, &memRecordBackend{}, stubMemory{recall: recall}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	reply, ok := lastReply(sink)
	if !ok {
		t.Fatal("the turn must reply")
	}
	const cutNoticeBytes = 269
	want := (cutNoticeBytes + 3) / 4
	for _, part := range reply.Injected {
		if part.Part != contracts.ContextMemory {
			continue
		}
		if part.Tokens != want || part.Tokens > 120 {
			t.Fatalf("a cut recall must report its capped size: got %d tokens, want %d (cap 120)", part.Tokens, want)
		}
		return
	}
	t.Fatalf("the reply must report the memory block, got %+v", reply.Injected)
}

type drainingRecallOrch struct {
	memBudgetDigestOrch

	contextCalls int
	asked        int
	targeted     string
}

func (o *drainingRecallOrch) Context(context.Context) string {
	o.contextCalls++
	return "drained"
}

func (o *drainingRecallOrch) ContextFor(context.Context, string, int) string {
	o.asked++
	return o.targeted
}

func TestMemoryContextNeverDrainsThePendingRecallOfATargetedOrchestrator(t *testing.T) {
	orch := &drainingRecallOrch{targeted: "targeted"}
	got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", 60, i18n.English)
	if orch.contextCalls != 0 {
		t.Fatalf("Context drains the pending recall, it must not be called on a budgeted turn, got %d calls", orch.contextCalls)
	}
	if orch.asked != 1 || got != "targeted" {
		t.Fatalf("the targeted recall must be asked once and kept, got %q after %d asks", got, orch.asked)
	}
}

func testNoticeRender() func(i18n.Language, int) string {
	messages := newBridgeMessages(testLogger())
	return func(lang i18n.Language, tokens int) string {
		return renderMemoryNotice(messages, lang, tokens)
	}
}

func testMemoryFloor() int {
	return noticeFloor(testNoticeRender())
}

func TestAgentMemoryBudgetReaderDoesNotRecomputeTheFloorPerTurn(t *testing.T) {
	agentsRoot := t.TempDir()
	writeAgentMemoryBudget(t, agentsRoot, "ada", `{"recallTokens": 200}`)
	renders := 0
	catalog, err := loadBridgeCatalog(testLogger())
	if err != nil {
		t.Fatal(err)
	}
	messages := &bridgeMessages{catalog: func() (*i18n.Catalog, error) {
		renders++
		return catalog, nil
	}}
	read := agentMemoryBudgetReader(agentsRoot, "ada", messages)
	afterBuild := renders
	if afterBuild == 0 {
		t.Fatal("building the reader must compute the notice floor once")
	}
	for range 50 {
		got, err := read()
		if err != nil || got != 200 {
			t.Fatalf("the budget must read 200, got %d, %v", got, err)
		}
	}
	if renders != afterBuild {
		t.Fatalf("reading the budget %d times rendered the notice %d more times, the floor must be computed once", 50, renders-afterBuild)
	}
}

func TestFramedRecallWhoseFirstLineOverflowsKeepsItsEnvelope(t *testing.T) {
	limit := 120
	framed := "<memory>\n" + strings.Repeat("remembered fact ", 40) + "\nsecond fact\n</memory>"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		orch := &memBudgetRecallOrch{recall: framed, memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
		got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", limit, lang)
		if !strings.HasPrefix(got, "<memory>\n") || !strings.HasSuffix(got, "\n</memory>") {
			t.Fatalf("language %v: a cut framed recall must keep <memory> and </memory>, got %q", lang, got)
		}
		if tokens := (len(got) + 3) / 4; tokens > limit {
			t.Fatalf("language %v: the framed block takes %d tokens, cap is %d: %q", lang, tokens, limit, got)
		}
		if !strings.Contains(got, strconv.Itoa(limit)) {
			t.Fatalf("language %v: the envelope must carry the notice naming the cap %d, got %q", lang, limit, got)
		}
	}
}
