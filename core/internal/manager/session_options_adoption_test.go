package manager

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestAdoptionGrantsTheChatGatewayOnATerminalHome(t *testing.T) {
	h := &Handler{messages: clitext.NewMessages(), defaultGateways: []string{"chat"}}
	terminal := home.Ref{ID: home.Terminal, Type: home.Terminal}

	adopted, err := h.parseSessionOptions(contracts.Input{}, home.Place{Home: terminal, Adopted: "adopted-session"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(adopted.gateways, []string{"chat"}) {
		t.Fatalf("adopted session on a terminal home gateways = %v, want the default chat gateway", adopted.gateways)
	}

	plain, err := h.parseSessionOptions(contracts.Input{}, home.Place{Home: terminal})
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.gateways) != 0 {
		t.Fatalf("session on a terminal home gateways = %v, want none", plain.gateways)
	}
}
