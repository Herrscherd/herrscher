package bridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestRunOneTurnRefusesADanglingMemoryBudgetDirectoryBeforeTheBackend(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "alpha")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	backend := &memRecordBackend{}
	sink := &recordSink{}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), memoryBudget: AgentMemoryBudgetReader(testLogger(), root, "alpha")}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	if err := runOneTurn(context.Background(), sink, backend, stubMemory{recall: "MEM"}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("a refused turn must not fail the hub, got %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", backend.calls)
	}
	reply, ok := lastReply(sink)
	if !ok || !strings.Contains(reply.Text, "The memory budget directory of agent alpha cannot be read") {
		t.Fatalf("the dangling memory budget directory must be named to the operator with its own text, got %+v", sink.events)
	}
	if strings.Contains(reply.Text, root) {
		t.Fatalf("the refusal must not name the agents root, got %q", reply.Text)
	}
	if reply.Outcome != contracts.TurnFailed {
		t.Fatalf("the refusal must end the turn as failed, got outcome %q", reply.Outcome)
	}
}

func TestRunOneTurnRefusesAnUnreadableSkillsBudgetBeforeTheBackend(t *testing.T) {
	_, skillErr := AgentSkillBudget(t.TempDir(), "../escape")
	if skillErr == nil {
		t.Fatal("an invalid agent name must be an error, not a silent unbounded budget")
	}
	backend := &memRecordBackend{}
	sink := &recordSink{}
	aff := affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger()), skillErr: skillErr}
	event := contracts.Event{T: eventwire.EventInput, Text: "hi"}
	if err := runOneTurn(context.Background(), sink, backend, stubMemory{recall: "MEM"}, event, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("a refused turn must not fail the hub, got %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", backend.calls)
	}
	reply, ok := lastReply(sink)
	if !ok || !strings.Contains(reply.Text, "The skills budget cannot be read") {
		t.Fatalf("the unreadable skills budget must be named to the operator, got %+v", sink.events)
	}
	if reply.Outcome != contracts.TurnFailed {
		t.Fatalf("the refusal must end the turn as failed, got outcome %q", reply.Outcome)
	}
}

func TestMemoryContextFramedRecallWithNoRoomKeepsOnlyTheNotice(t *testing.T) {
	framed := "<memory>\n" + strings.Repeat("remembered fact ", 40) + "\n</memory>"
	floor := testMemoryFloor()
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		orch := &memBudgetRecallOrch{recall: framed, memBudgetDigestOrch: memBudgetDigestOrch{digest: "unused"}}
		got, _ := memoryContext(context.Background(), testLogger(), orch, "deploy", floor, lang)
		if strings.Contains(got, "remembered fact") {
			t.Fatalf("language %v: a framed recall with no room must keep no cut body, got %q", lang, got)
		}
		if tokens := contextwindow.EstimateTokens(got); tokens > floor {
			t.Fatalf("language %v: the block takes %d tokens, cap is %d: %q", lang, tokens, floor, got)
		}
	}
}

func TestMemoryContextDoesNotInventAnOpeningTagForAFlatDigest(t *testing.T) {
	for _, digest := range []string{"</details>", "digest line\n</details>"} {
		got, _ := memoryContext(context.Background(), testLogger(), memBudgetDigestOrch{digest: digest}, "deploy", 2, i18n.English)
		if strings.Contains(got, "<details>") {
			t.Fatalf("a flat digest ending in a closing tag must not gain an opening tag, digest %q, got %q", digest, got)
		}
		if !strings.Contains(got, "The memory recall is cut to 2 tokens") {
			t.Fatalf("the cut digest must still end with its notice, digest %q, got %q", digest, got)
		}
	}
}
