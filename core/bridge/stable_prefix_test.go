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
	aff := affordances{caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}}
	got := blockPartsOf(composeTurnContext("MEM", nil, aff, i18n.English))
	want := []contracts.ContextPart{contracts.ContextMemory, contracts.ContextSkills, contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
}

func TestStablePrefixOnPutsTheStableBlocksBeforeMemory(t *testing.T) {
	aff := affordances{caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	turn := composeTurnContext("MEM", nil, aff, i18n.English)
	got := blockPartsOf(turn)
	want := []contracts.ContextPart{contracts.ContextDelegation, contracts.ContextCapabilities, contracts.ContextIdentity, contracts.ContextSkills, contracts.ContextMemory}
	if !slices.Equal(got, want) {
		t.Fatalf("block order = %v, want %v", got, want)
	}
	wantText := capabilitiesBlock(aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator + "MEM"
	if turn.String() != wantText {
		t.Fatalf("turn context:\n got %q\nwant %q", turn.String(), wantText)
	}
}

func TestStablePrefixKeepsTheBytesBeforeMemoryIdenticalAcrossMemoryChanges(t *testing.T) {
	aff := affordances{caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: true}
	first := composeTurnContext("MEM ONE", nil, aff, i18n.English).String()
	second := composeTurnContext("MEM TWO", nil, aff, i18n.English).String()
	prefix := capabilitiesBlock(aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator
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
				return "MEM ONE" + blockSeparator + capabilitiesBlock(aff.caps) + blockSeparator + identityBlock(aff.user)
			},
		},
		"on leads with the stable blocks": {
			stable: true,
			want: func(aff affordances) string {
				return capabilitiesBlock(aff.caps) + blockSeparator + identityBlock(aff.user) + blockSeparator + "MEM ONE"
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			backend := &noHistoryBackend{}
			aff := affordances{caps: "  session: list", user: identity.Identity{Name: "Jane Doe"}, stable: tc.stable, ledger: newContextLedger(true)}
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
