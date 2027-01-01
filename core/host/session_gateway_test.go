package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheTableRunsOnlyTheGatewaysItHoldsByTheirExactKind(t *testing.T) {
	sessions := newSessionTable(tableNeeds{messages: clitext.NewMessages(), gateways: []Deps{kindedDep("gateway-a"), {}}})
	if !sessions.runsGateway("gateway-a") {
		t.Fatal("a gateway of the daemon is not known")
	}
	for _, unknown := range []string{"gateway-b", "Gateway-A", "gateway-a ", ""} {
		if sessions.runsGateway(unknown) {
			t.Fatalf("gateway %q does not run", unknown)
		}
	}
}
