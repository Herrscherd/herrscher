package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const shareTestOwnedByAna = "testbackend:ana"

func principalCtx(t *testing.T, id string) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), corePrincipalKey{}, authz.Principal{ID: id})
}

func addShareTestConnectionOwnedBy(t *testing.T, store *state.State, connection, owner string) {
	t.Helper()
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := store.AddDeclaredConnection(connection, "testbackend", owner, false, live); err != nil {
		t.Fatal(err)
	}
}

func shareTestRelay(t *testing.T, connections ...string) *relayHub {
	t.Helper()
	proxy := relayTestProxy(t, nil)
	for _, connection := range connections {
		grantRelayed(t, proxy, connection, "s1")
	}
	relay := &relayHub{}
	relay.attach(proxy, nil)
	return relay
}

func TestRevokeRefusesAUserWithoutTheManageRight(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	relay := shareTestRelay(t, shareTestConnection)
	_, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestConnection}))
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight", err)
	}
	if !strings.Contains(err.Error(), "manage") {
		t.Fatalf("refusal %q does not name the manage right", err)
	}
	requireAccessRefusedNotice(t, err)
}

func TestRevokeRefusesAShareHolderBelowAdministrator(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelWrite.String())
	relay := shareTestRelay(t, shareTestConnection)
	_, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestConnection}))
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight", err)
	}
}

func TestRevokeAllowsTheOwnerAndTheAdministrator(t *testing.T) {
	store := shareTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, "ana")
	addShareTestConnectionOwnedBy(t, store, shareTestConnection, state.LocalPersonID)
	putShareTest(t, store, shareTestConnection, contracts.LevelAdmin.String())
	relay := shareTestRelay(t, shareTestOwnedByAna, shareTestConnection)
	if _, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestConnection})); err != nil {
		t.Fatalf("administrator refused: %v", err)
	}
	if _, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestOwnedByAna})); err != nil {
		t.Fatalf("owner refused: %v", err)
	}
}

func TestRevokeAllowsTheLocalPrincipalAndTheSuperAdmin(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	relay := shareTestRelay(t, shareTestConnection)
	if _, err := revokeRelayedGrants(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestConnection})); err != nil {
		t.Fatalf("local principal refused: %v", err)
	}
}

func TestLogRefusesAUserWithoutTheManageRight(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead.String())
	relay := shareTestRelay(t, shareTestConnection)
	_, err := connectionLogText(principalCtx(t, "ana"), newHostMessages(), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestConnection}))
	if !errors.Is(err, errConnectionLogRight) {
		t.Fatalf("err = %v, want errConnectionLogRight", err)
	}
}

func TestLogAllowsTheOwner(t *testing.T) {
	store := shareTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, "ana")
	relay := shareTestRelay(t, shareTestOwnedByAna)
	if _, err := connectionLogText(principalCtx(t, "ana"), newHostMessages(), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connRefParam: shareTestOwnedByAna})); err != nil {
		t.Fatalf("owner refused: %v", err)
	}
}

func TestShareRecordsTheShareForTheOwner(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection, "ana"}, Args: map[string]string{connAccessParam: contracts.LevelWrite.String()}}
	if _, err := shareConnection(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, &relayHub{}, input); err != nil {
		t.Fatal(err)
	}
	share, found := store.ShareOf(shareTestConnection, "ana")
	if !found {
		t.Fatal("share not recorded")
	}
	if share.Level != contracts.LevelWrite.String() || share.GrantedBy != state.LocalPersonID {
		t.Fatalf("share = %+v", share)
	}
}

func TestShareRefusesAUserWithoutTheManageRight(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection, "ana"}}
	_, err := shareConnection(principalCtx(t, "ana"), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, &relayHub{}, input)
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight", err)
	}
}

func TestShareNeedsExactlyOneTarget(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection}}
	_, err := shareConnection(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, &relayHub{}, input)
	if !errors.Is(err, errConnectionShareTarget) {
		t.Fatalf("err = %v, want errConnectionShareTarget", err)
	}
}

func TestShareRefusesAnUnknownLevel(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection, "ana"}, Args: map[string]string{connAccessParam: "lecture"}}
	_, err := shareConnection(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, &relayHub{}, input)
	if !errors.Is(err, errConnectionShareLevel) {
		t.Fatalf("err = %v, want errConnectionShareLevel", err)
	}
}

func TestUnshareRemovesTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead.String())
	proxy := relayTestProxy(t, nil)
	grantAs(t, proxy, "s-ana", "ana")
	grantAs(t, proxy, "s-local", state.LocalPersonID)
	relay := &relayHub{}
	relay.attach(proxy, nil)
	input := contracts.Input{Rest: []string{shareTestConnection, "ana"}}
	if _, err := unshareConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, store, relay, input); err != nil {
		t.Fatal(err)
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); found {
		t.Fatal("share still present after unshare")
	}
	if left := proxy.RevokeLease(shareTestConnection, "s-ana"); left != 0 {
		t.Fatalf("grants of the unshared person left = %d, want 0", left)
	}
	if left := proxy.RevokeLease(shareTestConnection, "s-local"); left != 1 {
		t.Fatalf("grants of the owner left = %d, want 1", left)
	}
}

func TestSharedListHidesConnectionsTheCallerDoesNotManage(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead.String())
	text, err := listShares(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, store, contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, shareTestConnection) {
		t.Fatalf("list leaks a share the caller cannot manage: %q", text)
	}
}

func grantAs(t *testing.T, proxy *keyproxy.Proxy, session, person string) {
	t.Helper()
	lease := keyproxy.Lease{Connection: shareTestConnection, Session: session, Person: person, Level: contracts.LevelRead, TTL: relayLeaseTTL}
	if _, err := proxy.Grant(relayTestRoute(t), lease); err != nil {
		t.Fatalf("Grant: %v", err)
	}
}

func TestLoweringAShareEndsTheGrantsItGave(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend.String())
	proxy := relayTestProxy(t, nil)
	grantAs(t, proxy, "s-ana", "ana")
	relay := &relayHub{}
	relay.attach(proxy, nil)
	input := contracts.Input{Rest: []string{shareTestConnection, "ana"}, Args: map[string]string{connAccessParam: contracts.LevelRead.String()}}
	if _, err := shareConnection(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, store, connectionTestCatalog(t, ""), relay, input); err != nil {
		t.Fatal(err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("grants at the old level left = %d, want 0", left)
	}
}

func TestSharedListShowsEachOriginAndNoToken(t *testing.T) {
	const second = "testbackend:second"
	store := shareTestStore(t, shareTestConnection, second)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead.String())
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := store.PutShare(state.Share{Connection: second, Kind: state.ShareToPerson, Target: "ana", Level: contracts.LevelRead.String(), Origin: state.ShareOriginAlways, GrantedBy: state.LocalPersonID}, live); err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx(t, authz.LocalPrincipal)
	text, err := listShares(ctx, clitext.NewMessages(), i18n.English, store, contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{state.ShareOriginCommand, state.ShareOriginAlways} {
		if !strings.Contains(text, origin) {
			t.Fatalf("text list %q does not show origin %q", text, origin)
		}
	}
	body, err := listShares(ctx, clitext.NewMessages(), i18n.English, store, contracts.Input{JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	var shares []state.Share
	if err := json.Unmarshal([]byte(body), &shares); err != nil {
		t.Fatalf("json list %q: %v", body, err)
	}
	origins := make(map[string]bool)
	for _, share := range shares {
		origins[share.Origin] = true
	}
	if !origins[state.ShareOriginCommand] || !origins[state.ShareOriginAlways] || len(origins) != 2 {
		t.Fatalf("json origins = %v, want command and always", origins)
	}
	for _, output := range []string{text, body} {
		if strings.Contains(strings.ToLower(output), "token") || strings.Contains(output, "hsk_") {
			t.Fatalf("list output carries a token: %q", output)
		}
	}
}

func TestSharedListJSONIsAnEmptyArrayWhenNothingIsShared(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	text, err := listShares(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, store, contracts.Input{JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	if text != "[]" {
		t.Fatalf("json = %q, want []", text)
	}
}

func TestRevokeBySessionAllowsThePersonOfTheSession(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	if err := store.AddSessionInSlot(state.Session{Name: "s-ana", Person: "ana"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "s-local"}, nil); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t)
	if _, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connSessionParam: "s-ana"})); err != nil {
		t.Fatalf("person of the session refused: %v", err)
	}
	_, err := revokeRelayedGrants(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, relay, store, connectionInput(map[string]string{connSessionParam: "s-local"}))
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("other session: err = %v, want errConnectionRight", err)
	}
}
