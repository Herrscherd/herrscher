package host

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func orgLeafRegistry(t *testing.T, store *state.State, relay *relayHub, source *usageSource) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	family := orgFamily{
		messages:    clitext.NewMessages(),
		cliMessages: clitext.NewMessages(),
		lang:        func() i18n.Language { return i18n.English },
		store:       store,
		relay:       relay,
		usage:       source,
	}
	if err := mountOrgFamily(reg, family); err != nil {
		t.Fatal(err)
	}
	return reg
}

func orgLeafRun(t *testing.T, reg *cli.Registry, who, verb string, input contracts.Input) string {
	t.Helper()
	res, err := reg.Run(principalCtx(t, who), orgLeafNamed(t, verb), input)
	if err != nil {
		t.Fatalf("org %s as %s: %v", verb, who, err)
	}
	text, err := cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
	if err != nil {
		t.Fatalf("org %s as %s: rendering: %v", verb, who, err)
	}
	return text
}

func orgLeafInviteToken(t *testing.T, reg *cli.Registry) string {
	t.Helper()
	text := orgLeafRun(t, reg, authz.LocalPrincipal, verbOrgInvite, orgTestInput([]string{orgTestName}, map[string]string{orgRoleParam: orgRoleMemberEN}))
	return tokenOfInviteText(t, text)
}

func orgLeafMemberJoins(t *testing.T, reg *cli.Registry) {
	t.Helper()
	orgLeafRun(t, reg, reviewAna, verbOrgJoin, orgTestInput([]string{orgLeafInviteToken(t, reg)}, nil))
}

func TestOrgCreateLeafCreatesTheOrganisationWithTheOperatorAsAdministrator(t *testing.T) {
	store := shareTestStore(t)
	reg := orgLeafRegistry(t, store, &relayHub{}, nil)
	orgLeafRun(t, reg, authz.LocalPrincipal, verbCreate, orgTestInput([]string{orgTestName}, nil))
	if _, ok := store.FindOrg(orgTestName); !ok {
		t.Fatal("org create did not create the organisation")
	}
	if role, ok := store.OrgRoleOf(orgTestName, state.LocalPersonID); !ok || role != state.OrgRoleAdmin {
		t.Fatalf("creator role = %q (member %v), want admin", role, ok)
	}
}

func TestOrgInviteLeafIssuesATokenThatJoinAccepts(t *testing.T) {
	store := orgTestStore(t)
	reg := orgLeafRegistry(t, store, &relayHub{}, nil)
	token := orgLeafInviteToken(t, reg)
	if _, _, err := store.AcceptInvite(state.InviteDigest(token), reviewAna, time.Now()); err != nil {
		t.Fatalf("the token org invite issued is refused: %v", err)
	}
}

func TestOrgJoinLeafAddsTheInvitedMember(t *testing.T) {
	store := orgTestStore(t)
	reg := orgLeafRegistry(t, store, &relayHub{}, nil)
	orgLeafMemberJoins(t, reg)
	if role, ok := store.OrgRoleOf(orgTestName, reviewAna); !ok || role != state.OrgRoleMember {
		t.Fatalf("joined role = %q (member %v), want member", role, ok)
	}
}

func TestOrgMembersLeafListsTheMembers(t *testing.T) {
	store := orgTestStore(t)
	reg := orgLeafRegistry(t, store, &relayHub{}, nil)
	orgLeafMemberJoins(t, reg)
	members := orgLeafRun(t, reg, reviewAna, verbOrgMembers, orgTestInput([]string{orgTestName}, nil))
	if !strings.Contains(members, reviewAna) {
		t.Fatalf("members %q do not list the member", members)
	}
}

func TestOrgUsageLeafRendersALineForTheMembersOwnCalls(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: time.Now(), Session: "beta", Person: reviewAna, Connection: shareTestConnection, In: 40, Out: 4, Cost: 1},
	}); err != nil {
		t.Fatal(err)
	}
	reg := orgLeafRegistry(t, store, &relayHub{}, &usageSource{ledger: ledger})
	orgLeafMemberJoins(t, reg)
	text := orgLeafRun(t, reg, reviewAna, verbOrgUsage, orgTestInput([]string{orgTestName}, nil))
	if !strings.Contains(text, "member "+reviewAna+": 1 calls") {
		t.Fatalf("usage %q has no line for the member's call", text)
	}
}

func TestOrgLeaveLeafRemovesTheMemberAndEndsHerLeases(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	reg := orgLeafRegistry(t, store, relay, nil)
	orgLeafMemberJoins(t, reg)
	grantAs(t, proxy, "s-ana", reviewAna)
	orgLeafRun(t, reg, reviewAna, verbOrgLeave, orgTestInput([]string{orgTestName}, nil))
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the member is still in the organisation after leaving")
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the departed member survived", left)
	}
}

func TestOrgRemoveLeafRemovesTheMemberAndEndsHerLeases(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	reg := orgLeafRegistry(t, store, relay, nil)
	orgLeafMemberJoins(t, reg)
	grantAs(t, proxy, "s-ana", reviewAna)
	orgLeafRun(t, reg, authz.LocalPrincipal, verbOrgRemove, orgTestInput([]string{orgTestName, reviewAna}, nil))
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the removed member is still in the organisation")
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the removed member survived", left)
	}
}
