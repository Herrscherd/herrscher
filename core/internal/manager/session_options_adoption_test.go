package manager

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAdoptionGrantsTheChatGatewayOnATerminalHome(t *testing.T) {
	h := &Handler{defaultGateways: []string{"discord"}}
	terminal := state.HomeRef{ID: state.HomeTerminal, Type: state.HomeTerminal}

	adopted, err := h.parseSessionOptions(contracts.Input{}, terminal, "adopted-session")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(adopted.gateways, []string{"discord"}) {
		t.Fatalf("adopted session on a terminal home gateways = %v, want the default chat gateway", adopted.gateways)
	}

	plain, err := h.parseSessionOptions(contracts.Input{}, terminal, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.gateways) != 0 {
		t.Fatalf("session on a terminal home gateways = %v, want none", plain.gateways)
	}
}
