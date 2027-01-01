package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func TestAnExMembersAdminShareGivesNoRightAnywhere(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	putShareTest(t, store, shareTestConnection, contracts.LevelAdmin)
	if err := store.LeaveOrg(orgTestName, reviewAna, false); err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx(t, reviewAna)
	if err := connectionview.Rights(store).Require(ctx, shareTestConnection); !errors.Is(err, connection.ErrRight) {
		t.Fatalf("manage: err = %v, want connection.ErrRight", err)
	}
	visible, err := connectionview.Rights(store).Managed(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if visible(shareTestConnection) {
		t.Fatal("an ex-member sees the shares of a connection they no longer reach")
	}
	if _, err := connection.NewStanding(store, time.Now).Hold(ctx, shareTestConnection, reviewAna, contracts.LevelRead); !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("hold: err = %v, want connection.ErrNotShared", err)
	}
	live := map[string]bool{shareTestConnection: true}
	if got := connection.Choose(store, reviewAna, "testbackend", live); got != "" {
		t.Fatalf("connection choice resolves to %q, want nothing", got)
	}
}

func TestLeavingDropsTheOnceGrantsOfTheOrganisationConnections(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	grant := connection.Grant{Connection: shareTestConnection, Person: reviewAna, Kind: connection.GrantOnce, Level: contracts.LevelRead, Expires: clock.Add(time.Hour)}
	if err := store.PutAccessGrant(grant, clock); err != nil {
		t.Fatal(err)
	}
	leaveOrgAs(t, store, &relay.Hub{}, reviewAna)
	reviewJoin(t, store, organisation.RoleMember)
	if _, spent, err := store.TakeOnceGrant(shareTestConnection, reviewAna, contracts.LevelRead, clock); err != nil || spent {
		t.Fatalf("a once grant from before the departure was spent after rejoining: spent = %v, err = %v", spent, err)
	}
}

func TestMovingAConnectionEndsItsLeases(t *testing.T) {
	store := orgTestStore(t)
	leases, proxy := shareTestRelay(t)
	grantAna(t, proxy)
	if err := moveToTheOrganisation(principalCtx(t, authz.LocalPrincipal), t, store, leases, shareTestConnection); err != nil {
		t.Fatalf("move: %v", err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("%d lease(s) survived the move of their connection", left)
	}
}

func TestAnExMemberCannotRequestAnOrganisationConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	if err := store.LeaveOrg(orgTestName, reviewAna, false); err != nil {
		t.Fatal(err)
	}
	rig := newAccessRig(t, store)
	_, err := rig.access.Request(principalCtx(t, reviewAna), shareTestConnection, contracts.LevelRead)
	if !errors.Is(err, connection.ErrNotMember) {
		t.Fatalf("request err = %v, want connection.ErrNotMember", err)
	}
	if n := len(rig.pending()); n != 0 {
		t.Fatalf("%d access question(s) asked for an ex-member, want none", n)
	}
}

func TestAnAnswerToAnExMembersQuestionIsRefused(t *testing.T) {
	store := orgTestStore(t)
	rig := newAccessRig(t, store)
	if _, err := rig.access.Hold(t.Context(), shareTestConnection, reviewAna, contracts.LevelRead); !errors.Is(err, connection.ErrAsked) {
		t.Fatalf("hold err = %v, want connection.ErrAsked", err)
	}
	id := rig.question(t).ID
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	reviewJoin(t, store, organisation.RoleMember)
	if err := store.LeaveOrg(orgTestName, reviewAna, false); err != nil {
		t.Fatal(err)
	}
	owner := WithLocalOperator(context.Background())
	for _, answer := range []connection.Answer{connection.AnswerOnce, connection.AnswerAlways} {
		if err := rig.access.Answer(owner, id, answer); !errors.Is(err, connection.ErrNotMember) {
			t.Fatalf("answer %v err = %v, want connection.ErrNotMember", answer, err)
		}
	}
	if _, found := store.ShareOf(shareTestConnection, reviewAna); found {
		t.Fatal("an answer created a share for an ex-member")
	}
	_, spent, err := store.TakeOnceGrant(shareTestConnection, reviewAna, contracts.LevelRead, rig.now)
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if spent {
		t.Fatal("an answer created a once grant for an ex-member")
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
