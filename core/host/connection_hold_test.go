package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

type countedHolder struct{ asked int }

func (h *countedHolder) Hold(context.Context, string, string, contracts.Level) (connection.Hold, error) {
	h.asked++
	return connection.Hold{Level: contracts.LevelRead}, nil
}

func TestABuildResolvesItsConnectionHoldOnce(t *testing.T) {
	holder := &countedHolder{}
	req := BackendRequest{Connection: shareTestConnection, Person: "ana", holder: holder}.withHoldMemo()
	for range 2 {
		if _, err := req.connectionHold(t.Context(), contracts.LevelRead); err != nil {
			t.Fatal(err)
		}
	}
	if holder.asked != 1 {
		t.Fatalf("holder asked %d times, want 1", holder.asked)
	}
}

func TestARequestWithoutAPersonHoldsNoConnection(t *testing.T) {
	holder := &countedHolder{}
	req := BackendRequest{Connection: shareTestConnection, Session: "guest", holder: holder}
	if _, err := req.connectionHold(t.Context(), contracts.LevelRead); !errors.Is(err, state.ErrCallerUnlinked) {
		t.Fatalf("err = %v, want state.ErrCallerUnlinked", err)
	}
	if holder.asked != 0 {
		t.Fatal("the holder was asked for nobody")
	}
}

func relayedTokenOf(req BackendRequest, hold connection.Hold) error {
	upstream := contracts.UpstreamDeclaration{BaseURL: "https://upstream.example.test"}
	decl := contracts.TokenDeclaration{Env: "TEST_TOKEN"}
	gateway := contracts.GatewayEnv{BaseURLEnv: "TEST_BASE_URL"}
	_, _, err := relayedTokenEnv(clitext.NewMessages(), req, hold, decl, gateway, upstream, "token")
	return err
}

func requireRefusedLease(t *testing.T, proxy *keyproxy.Proxy, err error) {
	t.Helper()
	if !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("token env err = %v, want connection.ErrNotShared", err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("%d lease(s) left after a refused grant, want none", left)
	}
}

func TestALeaseWhoseShareLevelDroppedBeforeItsGrantIsRefused(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	proxy := relayTestProxy(t, nil)
	req := BackendRequest{Connection: shareTestConnection, Session: "s-ana", Person: "ana", holder: connection.NewStanding(store, time.Now), Keys: proxy}
	hold, err := req.connectionHold(t.Context(), contracts.LevelRead)
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	requireRefusedLease(t, proxy, relayedTokenOf(req, hold))
}

func TestALeaseLostBeforeItsGrantIsReleasedAndRefused(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	proxy := relayTestProxy(t, nil)
	relay := &relayHub{}
	relay.attach(proxy, nil)
	req := BackendRequest{Connection: shareTestConnection, Session: "s-ana", Person: reviewAna, holder: connection.NewStanding(store, time.Now), Keys: proxy}
	hold, err := req.connectionHold(t.Context(), contracts.LevelRead)
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	if _, err := leaveOrg(principalCtx(t, reviewAna), clitext.NewMessages(), i18n.English, store, relay, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	requireRefusedLease(t, proxy, relayedTokenOf(req, hold))
}
