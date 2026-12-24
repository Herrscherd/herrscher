package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADenyEndsTheLeasesThePersonAlreadyHolds(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	proxy := relayTestProxy(t, nil)
	sessions.relay.attach(proxy, nil)
	grantAs(t, proxy, "s-ana", "ana")
	req := accessTestRequest(store, sessions)
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id

	if err := answerAccessQuestion(principalCtx(t, state.LocalPersonID), store, sessions, id, accessDeny); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if left := proxy.RevokePerson(shareTestConnection, "ana"); left != 0 {
		t.Fatalf("%d lease(s) survived a deny", left)
	}
}

func TestALeaseWhoseShareLevelDroppedBeforeItsGrantIsRefused(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	proxy := relayTestProxy(t, nil)
	req := BackendRequest{Connection: shareTestConnection, Session: "s-ana", Person: "ana", Shares: newShareLedger(store), Keys: proxy}
	held, err := req.shareLease()
	if err != nil {
		t.Fatalf("lease: %v", err)
	}
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)

	upstream := contracts.UpstreamDeclaration{BaseURL: "https://upstream.example.test"}
	decl := contracts.TokenDeclaration{Env: "TEST_TOKEN"}
	gateway := contracts.GatewayEnv{BaseURLEnv: "TEST_BASE_URL"}
	if _, _, err := relayedTokenEnv(clitext.NewMessages(), req, held, decl, gateway, upstream, "token"); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("token env err = %v, want errConnectionNotShared", err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("%d lease(s) left at the old level", left)
	}
}

func TestALeaseIsHeldByThePersonOfItsRequest(t *testing.T) {
	lease := sharedLease(BackendRequest{Connection: shareTestConnection, Session: "s1", Person: state.LocalPersonID}, accessLevel)
	if lease.Person != state.LocalPersonID {
		t.Fatalf("lease person = %q, want %q", lease.Person, state.LocalPersonID)
	}
}

func TestALeaseOfARequestWithoutAPersonIsHeldByNobody(t *testing.T) {
	lease := sharedLease(BackendRequest{Connection: shareTestConnection, Session: "guest"}, accessLevel)
	if lease.Person != "" {
		t.Fatalf("lease person = %q, want nobody", lease.Person)
	}
}

func TestAShareLeaseOfALocalRequestIsRevokedByTheLocalPerson(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	req := BackendRequest{Connection: shareTestConnection, Session: "s1", Person: state.LocalPersonID, Shares: newShareLedger(store)}
	held, err := req.shareLease()
	if err != nil {
		t.Fatalf("lease: %v", err)
	}
	if held.Person != state.LocalPersonID {
		t.Fatalf("lease person = %q, want %q", held.Person, state.LocalPersonID)
	}
}

func TestAOnceLeaseDeniedBeforeItsGrantIsNoLongerHeld(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	once := connection.Grant{Connection: shareTestConnection, Person: "ana", Kind: connection.GrantOnce, Level: accessLevel, Expires: clock.Add(time.Hour)}
	if err := store.PutAccessGrant(once, clock); err != nil {
		t.Fatal(err)
	}
	held, err := accessLease(context.Background(), accessTestRequest(store, sessions), accessLevel)
	if err != nil {
		t.Fatalf("lease: %v", err)
	}
	if !held.stillHeld() {
		t.Fatal("a fresh once lease is not held")
	}
	denial := connection.Grant{Connection: shareTestConnection, Person: "ana", Kind: connection.GrantDenied, Expires: clock.Add(time.Hour)}
	if err := store.PutAccessGrant(denial, clock); err != nil {
		t.Fatal(err)
	}
	if held.stillHeld() {
		t.Fatal("a once lease denied before its grant is still held")
	}
}
