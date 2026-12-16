package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestGatewayOfSessionNeverServesTerminalHome(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	for _, home := range []state.HomeRef{{ID: state.HomeTerminal, Type: state.HomeTerminal}, {}} {
		if dep, ok := gatewayOfSession(gws, home, nil); ok {
			t.Fatalf("home %+v served by %+v, want no gateway", home, dep)
		}
	}
	if dep, ok := gatewayOfSession(gws, state.HomeRef{ID: state.HomeTerminal, Type: state.HomeTerminal}, []string{"chat"}); !ok || dep.Gateway.Manifest().Kind != "chat" {
		t.Fatalf("named gateway = %+v, %v; want the chat gateway", dep, ok)
	}
}
