package bridge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/identity"
)

type ledgerBackend struct {
	mu      sync.Mutex
	token   string
	script  func(turn int, onEvent func(contracts.BackendEvent)) error
	prompts []contracts.Prompt
}

func (b *ledgerBackend) Respond(_ context.Context, prompt contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	b.mu.Lock()
	b.prompts = append(b.prompts, prompt)
	turn := len(b.prompts)
	b.mu.Unlock()
	if b.script != nil {
		if err := b.script(turn, onEvent); err != nil {
			return "", err
		}
	}
	return "ok", nil
}

func (b *ledgerBackend) Close() error { return nil }

func (b *ledgerBackend) ResumeToken() string { return b.token }

func (b *ledgerBackend) contexts() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.prompts))
	for i := range b.prompts {
		out = append(out, b.prompts[i].Context)
	}
	return out
}

type noHistoryBackend struct{ prompts []contracts.Prompt }

func (b *noHistoryBackend) Respond(_ context.Context, prompt contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	b.prompts = append(b.prompts, prompt)
	return "ok", nil
}

func (b *noHistoryBackend) Close() error { return nil }

func deltaAffordances(ledger *contextLedger) affordances {
	return affordances{log: testLogger(), messages: testMessages(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, ledger: ledger}
}

func runTurnWith(t *testing.T, backend contracts.Backend, aff affordances, incarnation, memory string) {
	t.Helper()
	runTurnText(t, backend, aff, incarnation, memory, "hello")
}

func runTurnText(t *testing.T, backend contracts.Backend, aff affordances, incarnation, memory, text string) {
	t.Helper()
	sink := &recordSink{}
	event := contracts.Event{T: eventwire.EventInput, Text: text, SessionIncarnation: incarnation}
	ctrl := &turnController{}
	if err := runOneTurn(context.Background(), sink, backend, stubMemory{recall: memory}, event, ctrl, nil, aff, nil, i18n.Language(0)); err != nil {
		t.Logf("turn ended with %v", err)
	}
}

func TestContextDeltaOmitsAnUnchangedBlockAndResendsAChangedOne(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(1000)}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM TWO")

	contexts := backend.contexts()
	if parts := splitBlocks(contexts[0]); len(parts) != 3 || parts[0] != "MEM ONE" || !kindCapabilities().holds(parts[1]) || !kindIdentity().holds(parts[2]) {
		t.Fatalf("first turn context = %q, want the memory, the capabilities, then the identity", contexts[0])
	}
	if contexts[1] != "" {
		t.Fatalf("second turn context = %q, want nothing resent when every block is unchanged", contexts[1])
	}
	if !strings.Contains(contexts[2], "MEM TWO") || strings.Contains(contexts[2], "MEM ONE") {
		t.Fatalf("third turn context = %q, want the changed memory alone", contexts[2])
	}
	if strings.Contains(contexts[2], "session: list") {
		t.Fatalf("third turn context = %q, want the unchanged capabilities block kept out", contexts[2])
	}
}

func TestContextDeltaSizesAnOmittedBlockAtItsFullSize(t *testing.T) {
	turn := composeTurnContext("MEM", nil, affordances{log: testLogger(), messages: testMessages(), caps: "  session: list"}, "", i18n.English).withMemoryItems(recallItems{count: countOf(2)})
	turn.blocks[0].omitted = true
	turn.blocks[1].omitted = true
	turn.blocks[3].omitted = true
	sizes := turn.sizes()
	if len(sizes) != len(turn.blocks) {
		t.Fatalf("sizes = %+v, want every block reported so the parts stay measured", sizes)
	}
	if want := (capabilitiesBytes + 3) / 4; sizes[3].Tokens != want || want == 0 {
		t.Fatalf("sizes = %+v, want the omitted capabilities at its full %d tokens: the model still holds it", sizes, want)
	}
	if sizes[0].Tokens == 0 {
		t.Fatalf("sizes = %+v, want the memory still sized", sizes)
	}
	if sizes[0].Items == nil || *sizes[0].Items != 2 {
		t.Fatalf("sizes = %+v, want the omitted memory to keep its 2 items: the model still holds them", sizes)
	}
	if strings.Contains(turn.String(), "session: list") {
		t.Fatalf("turn context = %q, want the omitted block left out of the prompt", turn.String())
	}
}

func TestContextDeltaOmittedMemoryEmitsNoKeysButKeepsItsCount(t *testing.T) {
	turn := composeTurnContext("MEM", nil, affordances{log: testLogger(), messages: testMessages()}, "", i18n.English).withMemoryItems(recallItems{count: countOf(2), keys: []string{"agents/a", "agents/b"}})
	memory := slices.IndexFunc(turn.blocks, func(block injectedBlock) bool { return block.part == contracts.ContextMemory })
	live := memoryPartOf(t, turn.sizesWithKeys())
	if !slices.Equal(live.Keys, []string{"agents/a", "agents/b"}) {
		t.Fatalf("sent memory keys = %v, want the two recalled keys", live.Keys)
	}
	turn.blocks[memory].omitted = true
	omitted := memoryPartOf(t, turn.sizesWithKeys())
	if omitted.Keys != nil {
		t.Fatalf("omitted memory keys = %v, want none: the model did not receive them again", omitted.Keys)
	}
	if omitted.Items == nil || *omitted.Items != 2 || omitted.Tokens != live.Tokens {
		t.Fatalf("omitted memory = %+v, want its 2 items and full size kept", omitted)
	}
}

type resetTrigger func(t *testing.T, backend *ledgerBackend, aff affordances)

func newIncarnationTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	runTurnWith(t, backend, aff, "inc-2", "MEM ONE")
}

func vendorChangedTrigger(t *testing.T, backend *ledgerBackend, _ affordances) {
	t.Helper()
	backend.token = "vendor-2"
}

func vendorLostTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	backend.token = ""
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
}

func noticeTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	backend.script = func(turn int, onEvent func(contracts.BackendEvent)) error {
		if turn == 2 {
			onEvent(contracts.BackendEvent{Kind: contracts.BackendKindNotice})
		}
		return nil
	}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
}

func attemptResetTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	backend.script = func(turn int, onEvent func(contracts.BackendEvent)) error {
		if turn == 2 {
			onEvent(contracts.BackendEvent{Kind: backendKindReset})
		}
		return nil
	}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
}

func failedTurnTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	backend.script = func(turn int, _ func(contracts.BackendEvent)) error {
		if turn == 2 {
			return errors.New("backend down")
		}
		return nil
	}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
}

func compactionTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	router := turnRouter{sink: &recordSink{}, backend: backend, aff: aff}
	if err := router.route(context.Background(), contracts.Event{T: compactwire.EventRequest}, i18n.Language(0)); err != nil {
		t.Fatalf("compact route: %v", err)
	}
}

func pruneTrigger(t *testing.T, backend *ledgerBackend, aff affordances) {
	t.Helper()
	router := turnRouter{sink: &recordSink{}, backend: backend, aff: aff}
	if err := router.route(context.Background(), contracts.Event{T: historywire.EventPrune}, i18n.Language(0)); err != nil {
		t.Fatalf("prune route: %v", err)
	}
}

func TestContextDeltaResetTriggersResendEverything(t *testing.T) {
	triggers := map[string]resetTrigger{
		"new session incarnation":            newIncarnationTrigger,
		"vendor session changed":             vendorChangedTrigger,
		"vendor session lost after the turn": vendorLostTrigger,
		"resume notice during the turn":      noticeTrigger,
		"attempt reset during the turn":      attemptResetTrigger,
		"failed turn":                        failedTurnTrigger,
		"compaction":                         compactionTrigger,
		"history prune":                      pruneTrigger,
	}
	for name, trigger := range triggers {
		t.Run(name, func(t *testing.T) {
			backend := &ledgerBackend{token: "vendor-1", script: usageScript(1000)}
			aff := deltaAffordances(newContextLedger(true))
			runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
			trigger(t, backend, aff)
			runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
			contexts := backend.contexts()
			last := contexts[len(contexts)-1]
			if !strings.Contains(last, "session: list") || !strings.Contains(last, "MEM ONE") {
				t.Fatalf("turn after %s = %q, want the full context resent", name, last)
			}
		})
	}
}

func TestContextDeltaStaysOffWhenTheSwitchIsOff(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1"}
	aff := deltaAffordances(newContextLedger(false))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	if contexts[0] != contexts[1] || !strings.Contains(contexts[1], "session: list") {
		t.Fatalf("contexts = %q, want every block sent on every turn when the switch is off", contexts)
	}
}

func TestContextDeltaSendsEverythingToBackendsWithoutHistory(t *testing.T) {
	backend := &noHistoryBackend{}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	if backend.prompts[0].Context != backend.prompts[1].Context || !strings.Contains(backend.prompts[1].Context, "session: list") {
		t.Fatalf("contexts = %q and %q, want a backend that keeps no history to get everything every turn", backend.prompts[0].Context, backend.prompts[1].Context)
	}
}

func TestContextDeltaSendsEverythingWithoutASessionIncarnation(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1"}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "", "MEM ONE")
	runTurnWith(t, backend, aff, "", "MEM ONE")
	contexts := backend.contexts()
	if contexts[0] != contexts[1] || !strings.Contains(contexts[1], "session: list") {
		t.Fatalf("contexts = %q, want full context when the session cannot be identified", contexts)
	}
}

func TestContextDeltaOneShotRouterWithoutLedgerSendsEverything(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1"}
	aff := deltaAffordances(nil)
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	if contexts[0] != contexts[1] || !strings.Contains(contexts[1], "session: list") {
		t.Fatalf("contexts = %q, want full context for a path with no ledger", contexts)
	}
}

func TestContextDeltaSessionsOnOneLedgerNeverReuseAnotherSessionsDigests(t *testing.T) {
	ledger := newContextLedger(true)
	alpha := &ledgerBackend{token: "vendor-a", script: usageScript(1000)}
	beta := &ledgerBackend{token: "vendor-b", script: usageScript(1000)}
	runTurnWith(t, alpha, deltaAffordances(ledger), "inc-a", "MEM ONE")
	runTurnWith(t, beta, deltaAffordances(ledger), "inc-b", "MEM ONE")
	runTurnWith(t, alpha, deltaAffordances(ledger), "inc-a", "MEM ONE")
	contexts := alpha.contexts()
	if !strings.Contains(contexts[1], "session: list") || !strings.Contains(contexts[1], "MEM ONE") {
		t.Fatalf("alpha's second turn after beta spoke = %q, want the full context, since the ledger holds beta's digests", contexts[1])
	}
}

func TestKeepsHistoryReadsOnlyTheResumeSignal(t *testing.T) {
	if keepsHistory(&noHistoryBackend{}) {
		t.Fatal("a backend without a resume token must not be treated as keeping history")
	}
	if !keepsHistory(&ledgerBackend{}) {
		t.Fatal("a backend exposing its resume token must be treated as keeping history")
	}
}

func usageScript(sizes ...int) func(turn int, onEvent func(contracts.BackendEvent)) error {
	return func(turn int, onEvent func(contracts.BackendEvent)) error {
		if turn-1 < len(sizes) {
			onEvent(contracts.BackendEvent{Kind: backendKindUsage, InTokens: sizes[turn-1]})
		}
		return nil
	}
}

func TestContextDeltaKeepsSendingOnlyTheDeltaWhileTheInputIsHigh(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(120_000, 120_000, 120_000)}
	aff := deltaAffordances(newContextLedger(true))
	for range 4 {
		runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	}
	for i, text := range backend.contexts()[1:] {
		if text != "" {
			t.Fatalf("turn %d context = %q, want only the delta while the input holds at 120000 tokens", i+2, text)
		}
	}
}

func TestContextDeltaResendsEverythingWhenTheResumeTokenIsEmpty(t *testing.T) {
	backend := &ledgerBackend{token: "", script: usageScript(120_000, 120_000)}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	if text := backend.contexts()[1]; !strings.Contains(text, "MEM ONE") {
		t.Fatalf("turn 2 context = %q, want the full context after a turn that left no resume token", text)
	}
}

func TestContextDeltaResendsEverythingWhenTheInputDropsSharply(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(90_000, 30_000)}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	if !strings.Contains(contexts[2], "session: list") {
		t.Fatalf("turn after a usage drop from 90000 to 30000 = %q, want the full context resent", contexts[2])
	}
}

func TestContextDeltaIgnoresAGrowingOrSlightlyShrinkingInput(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(60_000, 55_000)}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	if contexts := backend.contexts(); contexts[2] != "" {
		t.Fatalf("third turn context = %q, want no reset for a shrink that is not sharp", contexts[2])
	}
}

func TestContextDeltaResendsEverythingAfterASlashTurn(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1"}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnText(t, backend, aff, "inc-1", "MEM ONE", "/compact")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	if !strings.Contains(contexts[2], "session: list") || !strings.Contains(contexts[2], "MEM ONE") {
		t.Fatalf("turn after a slash turn = %q, want the full context, since the slash turn carried none to the model", contexts[2])
	}
}

func TestIsSlashTurnFollowsTheBackendRule(t *testing.T) {
	for text, want := range map[string]bool{"/context": true, "  /compact now": true, "\n/x": true, "hello /x": false, "": false} {
		if got := isSlashTurn(text); got != want {
			t.Fatalf("isSlashTurn(%q) = %t, want %t", text, got, want)
		}
	}
}

func TestContextLedgerIsSafeAcrossGoroutines(t *testing.T) {
	ledger := newContextLedger(true)
	ledger.observeInput(1000)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				turn := composeTurnContext("MEM", nil, affordances{log: testLogger(), messages: testMessages()}, "", i18n.English)
				_, plan := ledger.plan("inc-1", true, "vendor", "hello", turn)
				ledger.observeInput(1000)
				ledger.commit(plan, "vendor")
			}
		}()
	}
	wg.Wait()
	injected, _ := ledger.plan("inc-1", true, "vendor", "hello", composeTurnContext("MEM", nil, affordances{log: testLogger(), messages: testMessages()}, "", i18n.English))
	if got := injected.String(); got != "" {
		t.Fatalf("context after concurrent turns = %q, want the unchanged memory omitted for the session", got)
	}
}

func TestContextDeltaSendsEverythingWhileTheBackendNeverReportsUsage(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1"}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	for i, text := range contexts {
		if !strings.Contains(text, "session: list") || !strings.Contains(text, "MEM ONE") {
			t.Fatalf("turn %d context = %q, want the full context while the backend reports no input usage", i+1, text)
		}
	}
}

func TestContextDeltaOpensOnlyOnAnInputTokenReport(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: func(turn int, onEvent func(contracts.BackendEvent)) error {
		if turn == 1 {
			onEvent(contracts.BackendEvent{Kind: backendKindUsage, CacheRead: 5000})
		}
		return nil
	}}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	if contexts := backend.contexts(); !strings.Contains(contexts[1], "MEM ONE") {
		t.Fatalf("second turn context = %q, want the full context after a cache-only usage report with no input tokens", contexts[1])
	}
}

func TestContextDeltaResendsAfterACompactionLevelDrop(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(40_000, 21_000)}
	aff := deltaAffordances(newContextLedger(true))
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	contexts := backend.contexts()
	if strings.Contains(contexts[1], "session: list") {
		t.Fatalf("turn after 40000 input tokens = %q, want only the delta while the input is high and not falling", contexts[1])
	}
	if !strings.Contains(contexts[2], "session: list") {
		t.Fatalf("turn after the input fell from 40000 to 21000 = %q, want the full context resent after the compaction", contexts[2])
	}
}
