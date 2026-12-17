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
	aff := affordances{log: testLogger(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}}
	got := blockPartsOf(composeTurnContext("MEM", nil, aff, "", i18n.English))
	want := []contracts.ContextPart{contracts.ContextMemory, contracts.ContextSkills, contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
}

func TestStablePrefixOnPutsTheStableBlocksBeforeMemory(t *testing.T) {
	aff := affordances{log: testLogger(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	turn := composeTurnContext("MEM", nil, aff, "", i18n.English)
	got := blockPartsOf(turn)
	want := []contracts.ContextPart{contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity, contracts.ContextSkills, contracts.ContextMemory}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
	parts := splitBlocks(turn.String())
	if len(parts) != 3 || !kindCapabilities().holds(parts[0]) || !kindIdentity().holds(parts[1]) || parts[2] != "MEM" {
		t.Fatalf("turn context = %q, want the capabilities, the identity, then the memory", turn.String())
	}
}

func TestStablePrefixKeepsTheBytesBeforeMemoryIdenticalAcrossMemoryChanges(t *testing.T) {
	aff := affordances{log: testLogger(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	first := composeTurnContext("MEM ONE", nil, aff, "", i18n.English).String()
	second := composeTurnContext("MEM TWO", nil, aff, "", i18n.English).String()
	firstParts, secondParts := splitBlocks(first), splitBlocks(second)
	if len(firstParts) != 3 || len(secondParts) != 3 || !kindCapabilities().holds(firstParts[0]) || !kindIdentity().holds(firstParts[1]) {
		t.Fatalf("contexts %q and %q must both lead with the capabilities and the identity", first, second)
	}
	if firstParts[2] != "MEM ONE" || secondParts[2] != "MEM TWO" || firstParts[0] != secondParts[0] || firstParts[1] != secondParts[1] {
		t.Fatalf("contexts %q and %q must share their stable blocks and end with their memory", first, second)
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
			aff := affordances{log: testLogger(), caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: tc.stable, ledger: newContextLedger(true)}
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
	aff := affordances{log: testLogger(), roster: roster, caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	backend := &noHistoryBackend{}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM TWO")
	if len(backend.prompts) != 2 {
		t.Fatalf("backend received %d prompts, want 2", len(backend.prompts))
	}
	const wantRoster = "<delegation>\n" +
		"You can hand a full mission to another agent. It runs autonomously in its own " +
		"isolated worktree on its own backend and reports back to you when it is done " +
		"(async: you keep talking to the human meanwhile). To trigger it, end your reply " +
		"with ONE trailer line:\n" +
		"  ⟢ delegate: <agent> -> <mission>   spawn a named worker and get its result back\n" +
		"  ⟢ route: <mission>                let the host pick the best-matching agent\n" +
		"When a worker's result later lands in your turn, synthesize it for the human. " +
		"This requires your session to be an isolated, committed worktree." +
		"\nAvailable agents:\n  - cedar (backend: cedar)\n</delegation>"
	rosters := make([]string, 0, 2)
	for i, memory := range []string{"MEM ONE", "MEM TWO"} {
		got := backend.prompts[i].Context
		parts := splitBlocks(got)
		if len(parts) != 4 || !kindDelegation().holds(parts[0]) || parts[0] != wantRoster || !kindCapabilities().holds(parts[1]) || !kindIdentity().holds(parts[2]) || parts[3] != memory {
			t.Fatalf("turn %d context = %q, want the delegation listing cedar, capabilities, identity, then %q", i+1, got, memory)
		}
		rosters = append(rosters, parts[0])
	}
	if rosters[0] != rosters[1] {
		t.Fatalf("the roster block must be byte-identical across turns while the roster is unchanged, got %q then %q", rosters[0], rosters[1])
	}

	changed := aff
	changed.roster = stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}, {Name: "scout", Backend: "banyan"}}}
	runTurnWith(t, backend, changed, "inc-1", "MEM TWO")
	parts := splitBlocks(backend.prompts[2].Context)
	if len(parts) != 4 || !strings.Contains(parts[0], "\n  - scout (backend: banyan)\n") || parts[3] != "MEM TWO" {
		t.Fatalf("turn after a roster change = %q, want the delegation listing scout, then the memory", backend.prompts[2].Context)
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
