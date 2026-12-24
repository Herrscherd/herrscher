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
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const reviewAna = "ana"

func reviewJoin(t *testing.T, store *state.State, person string, role state.OrgRole) {
	t.Helper()
	digest := state.InviteDigest("invite-" + person)
	if err := store.IssueInvite(orgTestName, role, state.LocalPersonID, digest, time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AcceptInvite(digest, person, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func reviewMoveInput(connID string) contracts.Input {
	return orgTestInput([]string{connID}, map[string]string{orgToParam: state.OrgOwner(orgTestName)})
}

func TestAShareOfAdminDoesNotLetItsHolderMoveAConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleAdmin)
	putShareTest(t, store, shareTestConnection, contracts.LevelAdmin)
	_, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestConnection))
	if !errors.Is(err, errConnectionMoveRight) {
		t.Fatalf("err = %v, want errConnectionMoveRight: a share never moves a connection", err)
	}
	if owner := store.ConnectionOwner(shareTestConnection); owner != state.LocalPersonID {
		t.Fatalf("owner after refused move = %q, want %q", owner, state.LocalPersonID)
	}
}

func TestTheOwnerMovesItsConnectionOnlyWhenItAdministersTheTarget(t *testing.T) {
	store := orgTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	_, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestOwnedByAna))
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole: a member of the target cannot move into it", err)
	}
}

func TestTheOwnerWhoAdministersTheTargetMovesTheConnection(t *testing.T) {
	store := orgTestStore(t)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	reviewJoin(t, store, reviewAna, state.OrgRoleAdmin)
	if _, err := moveConnection(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestOwnedByAna)); err != nil {
		t.Fatalf("move: %v", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != state.OrgOwner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
}

func TestAnInviteWarnsThatItsTokenGivesAccessAndExpiresAfterADay(t *testing.T) {
	store := orgTestStore(t)
	text, err := inviteToOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, map[string]string{orgRoleParam: orgRoleMemberEN}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "gives access to whoever holds it") {
		t.Fatalf("invite reply %q lacks the holder warning", text)
	}
	token := tokenOfInviteText(t, text)
	if _, _, err := store.AcceptInvite(state.InviteDigest(token), reviewAna, time.Now().Add(25*time.Hour)); !errors.Is(err, state.ErrInviteExpired) {
		t.Fatalf("join after 25h: err = %v, want state.ErrInviteExpired", err)
	}
}

func TestAMemberCannotIssueAnAdministratorInvite(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	_, err := inviteToOrg(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, map[string]string{orgRoleParam: orgRoleAdminArg}))
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole", err)
	}
}

func TestTheLastAdministratorCannotBeRemoved(t *testing.T) {
	store := orgTestStore(t)
	_, err := removeOrgMember(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName, state.LocalPersonID}, nil))
	if !errors.Is(err, state.ErrOrgLastAdmin) {
		t.Fatalf("err = %v, want state.ErrOrgLastAdmin", err)
	}
}

func TestOnlyAnAdministratorRemovesAMember(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	reviewJoin(t, store, "bob", state.OrgRoleMember)
	_, err := removeOrgMember(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName, "bob"}, nil))
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole", err)
	}
	if _, ok := store.OrgRoleOf(orgTestName, "bob"); !ok {
		t.Fatal("bob was removed by a member")
	}
}

func TestRemovingAMemberRevokesTheLeasesOnTheOrganisationsConnections(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	grantAs(t, proxy, "s-ana", reviewAna)
	if _, err := removeOrgMember(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, relay, orgTestInput([]string{orgTestName, reviewAna}, nil)); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the removed member survived", left)
	}
	if kept := proxy.RevokeLease(shareTestConnection, "s1"); kept != 1 {
		t.Fatalf("the administrator's own lease ended %d times, want it to survive until revoked", kept)
	}
}

func TestLeavingRevokesTheLeasesOfTheDepartingPerson(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	grantAs(t, proxy, "s-ana", reviewAna)
	if _, err := leaveOrg(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, relay, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the departed member survived", left)
	}
}

func TestAnExMembersExplicitShareOfAnOrganisationConnectionDoesNotResolve(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{shareTestConnection: true}
	if got := sharedConnectionOf(store, reviewAna, "testbackend", live); got != shareTestConnection {
		t.Fatalf("member's share resolves to %q, want %q", got, shareTestConnection)
	}
	if _, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: reviewAna, Shares: newShareLedger(store)}); err != nil {
		t.Fatalf("member lease: %v", err)
	}
	if err := store.LeaveOrg(orgTestName, reviewAna); err != nil {
		t.Fatal(err)
	}
	if got := sharedConnectionOf(store, reviewAna, "testbackend", live); got != "" {
		t.Fatalf("ex-member's share resolves to %q, want nothing", got)
	}
	_, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: reviewAna, Shares: newShareLedger(store)})
	if !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("ex-member lease: err = %v, want errConnectionNotShared", err)
	}
}

func TestTheSoleMemberCannotLeaveAnOrganisationThatStillOwnsAConnection(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	_, err := leaveOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil))
	if !errors.Is(err, state.ErrOrgOwnsConnections) {
		t.Fatalf("err = %v, want state.ErrOrgOwnsConnections", err)
	}
	if _, ok := store.FindOrg(orgTestName); !ok {
		t.Fatal("the organisation was deleted while it owned a connection")
	}
}

func TestTheSoleMemberMayLeaveAnEmptyOrganisation(t *testing.T) {
	store := orgTestStore(t)
	if _, err := leaveOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if _, ok := store.FindOrg(orgTestName); ok {
		t.Fatal("the empty organisation was kept after its last member left")
	}
}

func TestAShareHolderCannotMakeAConnectionTheDefault(t *testing.T) {
	st := connectionTestState(t)
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := st.AddDeclaredConnection("testbackend:max-1", "testbackend", state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(state.Person{ID: reviewAna, Name: reviewAna, Identities: []string{reviewAna}}); err != nil {
		t.Fatal(err)
	}
	putShareTest(t, st, "testbackend:max-1", contracts.LevelSend)
	_, err := defaultConnection(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:max-1"}))
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight", err)
	}
}

func TestAMemberJourneyFromInvitationToDeparture(t *testing.T) {
	store := orgTestStore(t)
	text, err := inviteToOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, map[string]string{orgRoleParam: orgRoleMemberEN}))
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	reg := productionRegistry(t)
	for _, path := range [][]string{{"org", "join"}, {"org", "members"}, {"org", "usage"}, {"org", "leave"}} {
		req := authz.RequestOf(reg.Index().Verb(path))
		req.Principal = authz.Principal{ID: reviewAna}
		if ok, _ := authz.Decide(req, authz.Human(authz.RoleMember)); !ok {
			t.Fatalf("a member is refused %v", path)
		}
	}
	if _, err = joinOrg(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{tokenOfInviteText(t, text)}, nil)); err != nil {
		t.Fatalf("join: %v", err)
	}
	members, err := renderedText(listOrgMembers(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil)))
	if err != nil {
		t.Fatalf("members: %v", err)
	}
	if !strings.Contains(members, reviewAna) {
		t.Fatalf("members %q do not list the member", members)
	}
	if err = store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now}
	if err = ledger.Append(t.Context(), []usage.Record{
		{Time: time.Now(), Session: "beta", Person: reviewAna, Connection: shareTestConnection, In: 40, Out: 4, Cost: 1},
		{Time: time.Now(), Session: "alpha", Person: state.LocalPersonID, Connection: shareTestConnection, In: 100, Out: 10, Cost: 2},
	}); err != nil {
		t.Fatal(err)
	}
	report, err := renderedText(orgUsage(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &usageSource{ledger: ledger}, orgTestInput([]string{orgTestName}, nil)))
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if !strings.Contains(report, "member "+reviewAna+": 1 calls") || strings.Contains(report, "member "+state.LocalPersonID) {
		t.Fatalf("member usage %q should show only the member's own calls", report)
	}
	if _, err := leaveOrg(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the member is still in the organisation after leaving")
	}
}
