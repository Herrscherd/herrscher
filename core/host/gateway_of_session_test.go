package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestGatewayOfSessionNeverServesTerminalHome(t *testing.T) {
	gws := []Deps{{Gateway: kindGateway{"chat"}, Admin: labeledAdmin{"chat"}}}
	for _, current := range []home.Ref{{ID: home.Terminal, Type: home.Terminal}, {}} {
		if dep, ok := gatewayOfSession(gws, current, nil); ok {
			t.Fatalf("home %+v served by %+v, want no gateway", current, dep)
		}
	}
	if dep, ok := gatewayOfSession(gws, home.Ref{ID: home.Terminal, Type: home.Terminal}, []string{"chat"}); !ok || dep.Gateway.Manifest().Kind != "chat" {
		t.Fatalf("named gateway = %+v, %v; want the chat gateway", dep, ok)
	}
}
