package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestGatewayOfSessionNeverServesTerminalHomeWithoutTerminalGateway(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	home := state.HomeRef{ID: homeTerminalID, Type: kindTerminal}
	if dep, ok := gatewayOfSession(gws, home, nil); ok {
		t.Fatalf("terminal home served by %+v, want no gateway when none is terminal", dep)
	}
	if dep, ok := gatewayOfSession(gws, home, []string{"chat"}); !ok || dep.Gateway.Manifest().Kind != "chat" {
		t.Fatalf("named gateway = %+v, %v; want the chat gateway", dep, ok)
	}
}

func TestGatewayOfSessionRoutesTerminalHomeToTerminalGateway(t *testing.T) {
	gws := []Deps{
		{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}},
		{Gateway: kindGateway{kindTerminal}, Admin: labeledAdmin{"term"}},
	}
	home := state.HomeRef{ID: homeTerminalID, Type: kindTerminal}
	dep, ok := gatewayOfSession(gws, home, nil)
	if !ok || dep.Gateway.Manifest().Kind != kindTerminal {
		t.Fatalf("terminal home routed to %+v, %v; want the terminal gateway", dep, ok)
	}
}
