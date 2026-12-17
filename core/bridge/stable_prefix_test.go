package bridge

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/identity"
)

func blockPartsOf(turn turnContext) []contracts.ContextPart {
	parts := make([]contracts.ContextPart, 0, len(turn.blocks))
	for _, block := range turn.blocks {
		parts = append(parts, block.part)
	}
	return parts
}

func TestStablePrefixOffKeepsMemoryBeforeTheStableBlocks(t *testing.T) {
	aff := affordances{log: testLogger(), messages: testMessages(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}}
	got := blockPartsOf(composeTurnContext("MEM", nil, aff, "", i18n.English))
	want := []contracts.ContextPart{contracts.ContextMemory, contracts.ContextSkills, contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
}

func TestStablePrefixOnPutsTheStableBlocksBeforeMemory(t *testing.T) {
	aff := affordances{log: testLogger(), messages: testMessages(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	turn := composeTurnContext("MEM", nil, aff, "", i18n.English)
	got := blockPartsOf(turn)
	want := []contracts.ContextPart{contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity, contracts.ContextSkills, contracts.ContextMemory}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
	wantText := capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator + "MEM"
	if turn.String() != wantText {
		t.Fatalf("turn context:\n got %q\nwant %q", turn.String(), wantText)
	}
}

func TestStablePrefixKeepsTheBytesBeforeMemoryIdenticalAcrossMemoryChanges(t *testing.T) {
	aff := affordances{log: testLogger(), messages: testMessages(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	first := composeTurnContext("MEM ONE", nil, aff, "", i18n.English).String()
	second := composeTurnContext("MEM TWO", nil, aff, "", i18n.English).String()
	prefix := capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator
	if !strings.HasPrefix(first, prefix) || !strings.HasPrefix(second, prefix) {
		t.Fatalf("contexts %q and %q must both start with the stable prefix %q", first, second, prefix)
	}
	if !strings.HasSuffix(first, "MEM ONE") || !strings.HasSuffix(second, "MEM TWO") {
		t.Fatalf("contexts %q and %q must end with their memory", first, second)
	}
}

func TestStablePrefixReachesTheBackendInputThroughATurn(t *testing.T) {
	cases := map[string]struct {
		stable bool
		layout func(parts []string) bool
	}{
		"off keeps memory first": {
			stable: false,
			layout: func(parts []string) bool {
				return len(parts) == 3 && parts[0] == "MEM ONE" && kindCapabilities().holds(parts[1]) && kindIdentity().holds(parts[2])
			},
		},
		"on leads with the stable blocks": {
			stable: true,
			layout: func(parts []string) bool {
				return len(parts) == 3 && kindCapabilities().holds(parts[0]) && kindIdentity().holds(parts[1]) && parts[2] == "MEM ONE"
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			backend := &noHistoryBackend{}
			aff := affordances{log: testLogger(), messages: testMessages(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: tc.stable, ledger: newContextLedger(true)}
			runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
			if len(backend.prompts) != 1 {
				t.Fatalf("backend received %d prompts, want 1", len(backend.prompts))
			}
			if got := backend.prompts[0].Context; !tc.layout(splitBlocks(got)) {
				t.Fatalf("prompt context = %q, want the layout of the case", got)
			}
		})
	}
}

func TestStablePrefixKeepsTheRosterBlockIdenticalWhileTheRosterIsUnchanged(t *testing.T) {
	roster := stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}}}
	aff := affordances{log: testLogger(), messages: testMessages(), roster: roster, caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	prefixOf := func(a affordances) string {
		return delegationBlock(newBridgeMessages(testLogger()), a.roster, i18n.English) + blockSeparator + capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, a.caps) + blockSeparator + identityBlock(a.user) + blockSeparator
	}
	backend := &noHistoryBackend{}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM TWO")
	if len(backend.prompts) != 2 {
		t.Fatalf("backend received %d prompts, want 2", len(backend.prompts))
	}
	prefix := prefixOf(aff)
	for i, memory := range []string{"MEM ONE", "MEM TWO"} {
		if got := backend.prompts[i].Context; !strings.HasPrefix(got, prefix) || !strings.HasSuffix(got, memory) {
			t.Fatalf("turn %d context = %q, want the stable prefix %q then %q", i+1, got, prefix, memory)
		}
	}

	changed := aff
	changed.roster = stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}, {Name: "scout", Backend: "banyan"}}}
	runTurnWith(t, backend, changed, "inc-1", "MEM TWO")
	if got := backend.prompts[2].Context; strings.HasPrefix(got, prefix) {
		t.Fatalf("turn after a roster change kept the old prefix: %q", got)
	}
}

func TestStablePrefixWithContextDeltaResendsOnlyTheChangedMemory(t *testing.T) {
	backend := &ledgerBackend{token: "vendor-1", script: usageScript(1000)}
	aff := deltaAffordances(newContextLedger(true))
	aff.stable = true
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM TWO")

	contexts := backend.contexts()
	if parts := splitBlocks(contexts[0]); len(parts) != 3 || !kindCapabilities().holds(parts[0]) || !kindIdentity().holds(parts[1]) || parts[2] != "MEM ONE" {
		t.Fatalf("first turn context = %q, want the capabilities, the identity, then the memory", contexts[0])
	}
	if contexts[1] != "" {
		t.Fatalf("second turn context = %q, want nothing resent when every block is unchanged", contexts[1])
	}
	if contexts[2] != "MEM TWO" {
		t.Fatalf("third turn context = %q, want the changed memory alone", contexts[2])
	}
}
