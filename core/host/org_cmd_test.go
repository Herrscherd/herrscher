package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const orgTestName = "acme"

func orgTestInvite(t *testing.T, store *state.State, token string, expires time.Time) {
	t.Helper()
	if err := store.IssueInvite(orgTestName, state.OrgRoleMember, state.LocalPersonID, state.InviteDigest(token), expires, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func orgTestStore(t *testing.T) *state.State {
	t.Helper()
	store := shareTestStore(t, shareTestConnection)
	if err := store.CreateOrg(orgTestName, state.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	return store
}

func orgTestInput(rest []string, args map[string]string) contracts.Input {
	return contracts.Input{Rest: rest, Args: args}
}

func TestOrgCreateMakesTheOperatorAdministrator(t *testing.T) {
	store := shareTestStore(t)
	text, err := createOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, orgTestName) {
		t.Fatalf("reply %q does not name the organisation", text)
	}
	if role, ok := store.OrgRoleOf(orgTestName, state.LocalPersonID); !ok || role != state.OrgRoleAdmin {
		t.Fatalf("creator role = %q (member %v), want admin", role, ok)
	}
}

func TestOrgCreateRefusesAnExistingName(t *testing.T) {
	store := orgTestStore(t)
	_, err := createOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil))
	if !errors.Is(err, state.ErrOrgExists) {
		t.Fatalf("err = %v, want state.ErrOrgExists", err)
	}
}

func TestOrgCreateRefusesAMissingOrMalformedName(t *testing.T) {
	store := shareTestStore(t)
	for _, rest := range [][]string{nil, {"two words"}, {"a:b"}} {
		_, err := createOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput(rest, nil))
		if !errors.Is(err, errOrgOperand) {
			t.Fatalf("rest %v: err = %v, want errOrgOperand", rest, err)
		}
	}
}

func TestInviteRefusesAMemberAndNamesTheRequiredRole(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := inviteToOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil))
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole", err)
	}
}

func TestInviteByAnAdministratorIssuesATokenThatJoins(t *testing.T) {
	store := orgTestStore(t)
	text, err := inviteToOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, map[string]string{orgRoleParam: orgRoleMemberEN}))
	if err != nil {
		t.Fatal(err)
	}
	token := tokenOfInviteText(t, text)
	reply, err := joinOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{token}, nil))
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	if !strings.Contains(reply, orgTestName) {
		t.Fatalf("join reply %q does not name the organisation", reply)
	}
	if _, err := joinOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{token}, nil)); !errors.Is(err, state.ErrInviteUnknown) {
		t.Fatalf("second use of the token: err = %v, want state.ErrInviteUnknown", err)
	}
}

func tokenOfInviteText(t *testing.T, text string) string {
	t.Helper()
	sample, err := state.NewInviteToken()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range strings.Fields(text) {
		if len(field) == len(sample) {
			return field
		}
	}
	t.Fatalf("no token in invite reply %q", text)
	return ""
}

func TestAnExpiredInviteIsRefused(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "old-token", time.Now().Add(-time.Minute))
	_, err := joinOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{"old-token"}, nil))
	if !errors.Is(err, state.ErrInviteExpired) {
		t.Fatalf("err = %v, want state.ErrInviteExpired", err)
	}
}

func TestJoinWithoutATokenIsRefused(t *testing.T) {
	store := orgTestStore(t)
	_, err := joinOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput(nil, nil))
	if !errors.Is(err, errOrgOperand) {
		t.Fatalf("err = %v, want errOrgOperand", err)
	}
}

func TestMembersListsTheRosterForAMemberOnly(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	text, err := renderedText(listOrgMembers(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "ana") || !strings.Contains(text, state.LocalPersonID) {
		t.Fatalf("roster %q lacks a member", text)
	}
	if _, err := listOrgMembers(principalCtx(t, "carol"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, orgTestInput([]string{orgTestName}, nil)); !errors.Is(err, state.ErrOrgNotMember) {
		t.Fatalf("stranger: err = %v, want state.ErrOrgNotMember", err)
	}
}

func TestLeaveRemovesTheMemberAndKeepsTheOrganisationsConnections(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, "ana")
	if err := store.MoveConnectionToOrg(shareTestOwnedByAna, orgTestName); err != nil {
		t.Fatal(err)
	}
	if _, err := leaveOrg(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil)); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if _, ok := store.OrgRoleOf(orgTestName, "ana"); ok {
		t.Fatal("ana is still a member after leaving")
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != state.OrgOwner(orgTestName) {
		t.Fatalf("owner after leave = %q, want the organisation", owner)
	}
}

func TestTheLastAdministratorCannotLeaveWhileMembersRemain(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := leaveOrg(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{orgTestName}, nil))
	if !errors.Is(err, state.ErrOrgLastAdmin) {
		t.Fatalf("err = %v, want state.ErrOrgLastAdmin", err)
	}
}

func TestConnectionMoveKeepsSharesAndShowsTheOrganisationOwner(t *testing.T) {
	store := orgTestStore(t)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	text, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{shareTestConnection}, map[string]string{orgToParam: state.OrgOwner(orgTestName)}))
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if !strings.Contains(text, state.OrgOwner(orgTestName)) {
		t.Fatalf("reply %q does not show the new owner", text)
	}
	if owner := store.ConnectionOwner(shareTestConnection); owner != state.OrgOwner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
	if _, found := store.ShareOf(shareTestConnection, "ana"); !found {
		t.Fatal("the share given to ana was lost by the move")
	}
}

func TestConnectionMoveRefusesAMemberWhoIsNotAdministrator(t *testing.T) {
	store := orgTestStore(t)
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, "ana")
	_, err := moveConnection(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{shareTestOwnedByAna}, map[string]string{orgToParam: state.OrgOwner(orgTestName)}))
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != "ana" {
		t.Fatalf("owner changed to %q despite the refusal", owner)
	}
}

func TestConnectionMoveRefusesATargetThatIsNotAnOrganisation(t *testing.T) {
	store := orgTestStore(t)
	_, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{shareTestConnection}, map[string]string{orgToParam: "ana"}))
	if !errors.Is(err, errOrgTargetWrong) {
		t.Fatalf("err = %v, want errOrgTargetWrong", err)
	}
}

func TestConnectionMoveRefusesAConnectionAlreadyInTheOrganisation(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	_, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, orgTestInput([]string{shareTestConnection}, map[string]string{orgToParam: state.OrgOwner(orgTestName)}))
	if !errors.Is(err, state.ErrConnectionAlreadyInOrg) {
		t.Fatalf("err = %v, want state.ErrConnectionAlreadyInOrg", err)
	}
}

func TestAMemberOfTheOrganisationHoldsItsConnection(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	lease, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: "ana", Shares: newShareLedger(store)})
	if err != nil {
		t.Fatalf("relayLease for a member: %v", err)
	}
	if lease.Level != contracts.LevelSend {
		t.Fatalf("member level = %q, want %q", lease.Level, contracts.LevelSend)
	}
}

func renderedText(res contracts.Result, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
}
