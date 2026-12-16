package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnExMembersAdminShareGivesNoRightAnywhere(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	putShareTest(t, store, shareTestConnection, contracts.LevelAdmin.String())
	if err := store.LeaveOrg(orgTestName, reviewAna); err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx(t, reviewAna)
	if err := requireManage(ctx, store, shareTestConnection); !errors.Is(err, errConnectionRight) {
		t.Fatalf("manage: err = %v, want errConnectionRight", err)
	}
	visible, err := visibleShares(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if visible(shareTestConnection) {
		t.Fatal("an ex-member sees the shares of a connection they no longer reach")
	}
	owner := relayOwner{Session: "s1", Person: reviewAna, Shares: newShareLedger(store)}
	if _, err := relayLease(shareTestConnection, owner); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("relay lease: err = %v, want errConnectionNotShared", err)
	}
	live := map[string]bool{shareTestConnection: true}
	if got := sharedConnectionOf(store, reviewAna, "testbackend", live); got != "" {
		t.Fatalf("connection choice resolves to %q, want nothing", got)
	}
}

func TestLeavingDropsTheOnceGrantsOfTheOrganisationConnections(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	grant := state.AccessGrant{Connection: shareTestConnection, Person: reviewAna, Kind: state.AccessGrantOnce, Level: accessLevel.String(), Expires: clock.Add(time.Hour)}
	if err := store.PutAccessGrant(grant, clock); err != nil {
		t.Fatal(err)
	}
	if _, err := leaveOrg(principalCtx(t, reviewAna), newHostMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if _, spent, err := store.TakeOnceGrant(shareTestConnection, reviewAna, accessLevel.String(), clock); err != nil || spent {
		t.Fatalf("a once grant from before the departure was spent after rejoining: spent = %v, err = %v", spent, err)
	}
}

func TestMovingAConnectionEndsItsLeases(t *testing.T) {
	store := orgTestStore(t)
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	grantAs(t, proxy, "s-ana", reviewAna)
	input := orgTestInput([]string{shareTestConnection}, map[string]string{orgToParam: state.OrgOwner(orgTestName)})
	if _, err := moveConnection(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, store, relay, input); err != nil {
		t.Fatalf("move: %v", err)
	}
	if left := proxy.RevokeConnection(shareTestConnection); left != 0 {
		t.Fatalf("%d lease(s) survived the move of their connection", left)
	}
}

func TestAnExMemberCannotRequestAnOrganisationConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	if err := store.LeaveOrg(orgTestName, reviewAna); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection}}
	_, err := requestConnection(principalCtx(t, reviewAna), newHostMessages(), clitext.NewMessages(), i18n.English, store, catalog, sessions, input)
	if !errors.Is(err, state.ErrConnectionNotMember) {
		t.Fatalf("request err = %v, want state.ErrConnectionNotMember", err)
	}
	if n := len(sessions.access.pending()); n != 0 {
		t.Fatalf("%d access question(s) asked for an ex-member, want none", n)
	}
}

func TestAnAnswerToAnExMembersQuestionIsRefused(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	req := accessTestRequest(store, sessions)
	req.Person = reviewAna
	if _, err := accessLease(context.Background(), req, accessLevel); !errors.Is(err, errAccessAsked) {
		t.Fatalf("lease err = %v, want errAccessAsked", err)
	}
	id := accessTestPending(t, sessions).id
	if err := store.LeaveOrg(orgTestName, reviewAna); err != nil {
		t.Fatal(err)
	}
	owner := WithLocalOperator(context.Background())
	for _, scope := range []accessScope{accessOnce, accessAlways} {
		if err := answerAccessQuestion(owner, store, sessions, id, scope); !errors.Is(err, state.ErrConnectionNotMember) {
			t.Fatalf("answer %v err = %v, want state.ErrConnectionNotMember", scope, err)
		}
	}
	if _, found := store.ShareOf(shareTestConnection, reviewAna); found {
		t.Fatal("an answer created a share for an ex-member")
	}
	_, spent, err := store.TakeOnceGrant(shareTestConnection, reviewAna, accessLevel.String(), clock)
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if spent {
		t.Fatal("an answer created a once grant for an ex-member")
	}
}
