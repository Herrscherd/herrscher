package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func TestConnectionMoveKeepsSharesAndShowsTheOrganisationOwner(t *testing.T) {
	store := orgTestStore(t)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	text, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestConnection, organisation.Owner(orgTestName))
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if !strings.Contains(text, organisation.Owner(orgTestName)) {
		t.Fatalf("reply %q does not show the new owner", text)
	}
	if owner := store.ConnectionOwner(shareTestConnection); owner != organisation.Owner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); !found {
		t.Fatal("the share given to ana was lost by the move")
	}
}

func TestConnectionMoveRefusesAMemberWhoIsNotAdministrator(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(organisation.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, "ana")
	_, err := moveConnection(principalCtx(t, "ana"), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestOwnedByAna, organisation.Owner(orgTestName))
	if !errors.Is(err, organisation.ErrRole) {
		t.Fatalf("err = %v, want organisation.ErrRole", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != "ana" {
		t.Fatalf("owner changed to %q despite the refusal", owner)
	}
}

func TestConnectionMoveRefusesATargetThatIsNotAnOrganisation(t *testing.T) {
	store := orgTestStore(t)
	_, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestConnection, "ana")
	if !errors.Is(err, errOrgTargetWrong) {
		t.Fatalf("err = %v, want errOrgTargetWrong", err)
	}
}

func TestConnectionMoveRefusesAConnectionAlreadyInTheOrganisation(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	_, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestConnection, organisation.Owner(orgTestName))
	if !errors.Is(err, organisation.ErrAlreadyOwns) {
		t.Fatalf("err = %v, want organisation.ErrAlreadyOwns", err)
	}
}

func TestAShareOfAdminDoesNotLetItsHolderMoveAConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleAdmin)
	putShareTest(t, store, shareTestConnection, contracts.LevelAdmin)
	_, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestConnection, organisation.Owner(orgTestName))
	if !errors.Is(err, errConnectionMoveRight) {
		t.Fatalf("err = %v, want errConnectionMoveRight: a share never moves a connection", err)
	}
	if owner := store.ConnectionOwner(shareTestConnection); owner != authz.LocalPersonID {
		t.Fatalf("owner after refused move = %q, want %q", owner, authz.LocalPersonID)
	}
}

func TestTheOwnerMovesItsConnectionOnlyWhenItAdministersTheTarget(t *testing.T) {
	store := orgTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	reviewJoin(t, store, organisation.RoleMember)
	_, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestOwnedByAna, organisation.Owner(orgTestName))
	if !errors.Is(err, organisation.ErrRole) {
		t.Fatalf("err = %v, want organisation.ErrRole: a member of the target cannot move into it", err)
	}
}

func TestTheOwnerWhoAdministersTheTargetMovesTheConnection(t *testing.T) {
	store := orgTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	reviewJoin(t, store, organisation.RoleAdmin)
	if _, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), i18n.English, store, &relay.Hub{}, shareTestOwnedByAna, organisation.Owner(orgTestName)); err != nil {
		t.Fatalf("move: %v", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != organisation.Owner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
}

func TestAMemberOfTheOrganisationHoldsItsConnection(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(organisation.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	hold, err := connection.NewStanding(store, time.Now).Hold(t.Context(), shareTestConnection, "ana", contracts.LevelRead)
	if err != nil {
		t.Fatalf("hold of a member: %v", err)
	}
	if hold.Level != contracts.LevelSend {
		t.Fatalf("member level = %q, want %q", hold.Level, contracts.LevelSend)
	}
}

func TestAnExMembersExplicitShareOfAnOrganisationConnectionDoesNotResolve(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleMember)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{shareTestConnection: true}
	if got := connection.Choose(store, reviewAna, "testbackend", live); got != shareTestConnection {
		t.Fatalf("member's share resolves to %q, want %q", got, shareTestConnection)
	}
	standing := connection.NewStanding(store, time.Now)
	if _, err := standing.Hold(t.Context(), shareTestConnection, reviewAna, contracts.LevelRead); err != nil {
		t.Fatalf("member hold: %v", err)
	}
	if err := store.LeaveOrg(orgTestName, reviewAna, false); err != nil {
		t.Fatal(err)
	}
	if got := connection.Choose(store, reviewAna, "testbackend", live); got != "" {
		t.Fatalf("ex-member's share resolves to %q, want nothing", got)
	}
	_, err := standing.Hold(t.Context(), shareTestConnection, reviewAna, contracts.LevelRead)
	if !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("ex-member hold: err = %v, want connection.ErrNotShared", err)
	}
}

func TestAShareHolderCannotMakeAConnectionTheDefault(t *testing.T) {
	st := connectionTestState(t)
	catalog := connectionTestCatalog(t)
	createTestProfile(t, catalog, "max-1")
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := st.AddDeclaredConnection("testbackend:max-1", "testbackend", authz.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(organisation.Person{ID: reviewAna, Name: reviewAna, Identities: []string{reviewAna}}); err != nil {
		t.Fatal(err)
	}
	putShareTest(t, st, "testbackend:max-1", contracts.LevelSend)
	err := runConnection(principalCtx(t, reviewAna), connectionTestRegistry(t, st, catalog, &relay.Hub{}, nil), "default", nil, "testbackend:max-1")
	if !errors.Is(err, connection.ErrRight) {
		t.Fatalf("err = %v, want connection.ErrRight", err)
	}
}
