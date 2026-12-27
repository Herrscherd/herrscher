package plugincmd_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func TestNonContributorIsLeftAlone(t *testing.T) {
	collected := collectWithoutRefusal(t, contracts.GatewaySet{Gateway: quietGateway{}})
	if len(collected.Families) != 0 {
		t.Fatalf("a plain gateway contributes nothing, got %d families", len(collected.Families))
	}
}

func TestNilGatewayIsSkipped(t *testing.T) {
	collected := collectWithoutRefusal(t, contracts.GatewaySet{})
	if len(collected.Families) != 0 {
		t.Fatalf("an empty set contributes nothing, got %d families", len(collected.Families))
	}
}

func TestAGatewayWhoseCommandsFailIsRefusedAloneAndTheOthersStillCollect(t *testing.T) {
	collected := plugincmd.Collect([]contracts.GatewaySet{
		{Gateway: commandingGateway{kind: "broken", failure: errUnreadableCommands}},
		channelGateway(t, "healthy", readLeaf(t, "read")),
	})
	refusal := requireOneRefusal[*plugincmd.RefusedError](t, collected.Refused)
	if refusal.Kind != "broken" || !errors.Is(refusal, errUnreadableCommands) {
		t.Fatalf("refusal = %v, want the gateway broken and its cause", refusal)
	}
	if len(collected.Families) != 1 || collected.Families[0].Kind != "healthy" {
		t.Fatalf("families = %v, want only the healthy gateway", collected.Families)
	}
}

func TestAGatewayWhoseKindIsNoCommandNameIsRefused(t *testing.T) {
	collected := plugincmd.Collect([]contracts.GatewaySet{channelGateway(t, "Two Words", readLeaf(t, "read"))})
	refusal := requireOneRefusal[*plugincmd.RefusedError](t, collected.Refused)
	if refusal.Kind != "Two Words" || len(collected.Families) != 0 {
		t.Fatalf("refusal = %v, families = %v, want the gateway named and left out", refusal, collected.Families)
	}
}
