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
		want   func(aff affordances) string
	}{
		"off keeps memory first": {
			stable: false,
			want: func(aff affordances) string {
				return "MEM ONE" + blockSeparator + capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, aff.caps) + blockSeparator + identityBlock(aff.user)
			},
		},
		"on leads with the stable blocks": {
			stable: true,
			want: func(aff affordances) string {
				return capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator + "MEM ONE"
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
			if got, want := backend.prompts[0].Context, tc.want(aff); got != want {
				t.Fatalf("prompt context:\n got %q\nwant %q", got, want)
			}
		})
	}
}

func TestStablePrefixKeepsTheRosterBlockIdenticalWhileTheRosterIsUnchanged(t *testing.T) {
	roster := stubRoster{agents: []contracts.AgentInfo{{Name: "cedar", Backend: "cedar"}}}
	aff := affordances{log: testLogger(), messages: testMessages(), roster: roster, caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	backend := &noHistoryBackend{}
	runTurnWith(t, backend, aff, "inc-1", "MEM ONE")
	runTurnWith(t, backend, aff, "inc-1", "MEM TWO")
	if len(backend.prompts) != 2 {
		t.Fatalf("backend received %d prompts, want 2", len(backend.prompts))
	}
	const wantRoster = "<delegation>\n" +
		"You can hand a full mission to another agent. It runs autonomously in its own " +
		"isolated worktree on its own backend and reports back to you when it is done " +
		"(async: you keep talking to the human meanwhile). To start one, run " +
		"`herrscher session delegate --agent <agent> --task <mission>` from your shell: " +
		"it spawns a named worker and returns its session. To let the host pick the " +
		"best-matching agent, run `herrscher session route --task <mission>`. " +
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
