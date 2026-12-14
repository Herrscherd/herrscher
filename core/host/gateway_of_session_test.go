package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestGatewayOfSessionNeverServesTerminalHome(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	home := state.HomeRef{ID: state.HomeTerminal, Type: state.HomeTerminal}
	if dep, ok := gatewayOfSession(gws, home, nil); ok {
		t.Fatalf("terminal home served by %+v, want no gateway", dep)
	}
	if dep, ok := gatewayOfSession(gws, home, []string{"chat"}); !ok || dep.Gateway.Manifest().Kind != "chat" {
		t.Fatalf("named gateway = %+v, %v; want the chat gateway", dep, ok)
	}
}
