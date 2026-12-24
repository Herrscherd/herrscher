package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestALeaseLostBeforeItsGrantIsReleasedAndRefused(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	proxy := relayTestProxy(t, nil)
	relay := &relayHub{}
	relay.attach(proxy, nil)
	req := BackendRequest{Connection: shareTestConnection, Session: "s-ana", Person: reviewAna, Shares: newShareLedger(store), Keys: proxy}

	held, err := req.resolveLease(t.Context(), accessLevel)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if _, err := leaveOrg(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, relay, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}

	upstream := contracts.UpstreamDeclaration{BaseURL: "https://upstream.example.test"}
	decl := contracts.TokenDeclaration{Env: "TEST_TOKEN"}
	gateway := contracts.GatewayEnv{BaseURLEnv: "TEST_BASE_URL"}
	if _, _, err := relayedTokenEnv(clitext.NewMessages(), req, held, decl, gateway, upstream, "token"); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("token env err = %v, want errConnectionNotShared", err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("%d lease(s) left after a refused grant, want none", left)
	}
}
