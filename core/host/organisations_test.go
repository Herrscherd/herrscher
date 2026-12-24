package host

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	orgTestName = "acme"
	reviewAna   = "ana"
)

func orgTestInvite(t *testing.T, store *state.State, token string, expires time.Time) {
	t.Helper()
	if err := store.IssueInvite(orgTestName, organisation.RoleMember, state.LocalPersonID, organisation.InviteDigest(token), expires, time.Now()); err != nil {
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

func reviewJoin(t *testing.T, store *state.State, person string, role organisation.Role) {
	t.Helper()
	digest := organisation.InviteDigest("invite-" + person)
	if err := store.IssueInvite(orgTestName, role, state.LocalPersonID, digest, time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AcceptInvite(digest, person, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func tokenOfInviteText(t *testing.T, text string) string {
	t.Helper()
	sample, err := organisation.NewInviteToken()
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

func orgRegistry(t *testing.T, store *state.State, relay *relayHub, ledger usage.Ledger) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountOrganisations(reg, organisationHost{messages: clitext.NewMessages(), lang: fixedLanguage(i18n.English), store: store, relay: relay, ledger: ledger}); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runOrg(t *testing.T, reg *cli.Registry, who, verb string, input contracts.Input) string {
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

func leaveOrgAs(t *testing.T, store *state.State, relay *relayHub, who string) {
	t.Helper()
	runOrg(t, orgRegistry(t, store, relay, usage.Ledger{}), who, "leave", orgTestInput([]string{orgTestName}, nil))
}

func TestAMemberJourneyFromInvitationToDeparture(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now}
	reg := orgRegistry(t, store, &relayHub{}, ledger)
	named := orgTestInput([]string{orgTestName}, nil)
	runOrg(t, reg, authz.LocalPrincipal, "create", named)
	invited := runOrg(t, reg, authz.LocalPrincipal, "invite", orgTestInput([]string{orgTestName}, map[string]string{"role": "member"}))
	runOrg(t, reg, reviewAna, "join", orgTestInput([]string{tokenOfInviteText(t, invited)}, nil))
	if members := runOrg(t, reg, reviewAna, "members", named); !strings.Contains(members, reviewAna) {
		t.Fatalf("members %q do not list the member", members)
	}
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Append(t.Context(), []usage.Record{
		{Time: time.Now(), Session: "beta", Person: reviewAna, Connection: shareTestConnection, In: 40, Out: 4, Cost: 1},
		{Time: time.Now(), Session: "alpha", Person: state.LocalPersonID, Connection: shareTestConnection, In: 100, Out: 10, Cost: 2},
	}); err != nil {
		t.Fatal(err)
	}
	report := runOrg(t, reg, reviewAna, "usage", named)
	if !strings.Contains(report, "member "+reviewAna+": 1 calls") || strings.Contains(report, "member "+state.LocalPersonID) {
		t.Fatalf("member usage %q should show only the member's own calls", report)
	}
	runOrg(t, reg, reviewAna, "leave", named)
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the member is still in the organisation after leaving")
	}
}

func TestAMemberMayRunWhatConcernsTheirOwnPlace(t *testing.T) {
	reg := productionRegistry(t)
	for _, path := range [][]string{{"org", "join"}, {"org", "members"}, {"org", "usage"}, {"org", "leave"}} {
		req := authz.RequestOf(reg.Index().Verb(path))
		req.Principal = authz.Principal{ID: reviewAna}
		if ok, _ := authz.Decide(req, authz.Human(authz.RoleMember)); !ok {
			t.Fatalf("a member is refused %v", path)
		}
	}
}

func TestOrgUsageRefusesAPeriodItCannotRead(t *testing.T) {
	reg := orgRegistry(t, orgTestStore(t), &relayHub{}, usage.Ledger{Dir: t.TempDir(), Now: time.Now})
	_, err := reg.Run(principalCtx(t, authz.LocalPrincipal), orgLeafNamed(t, "usage"), orgTestInput([]string{orgTestName}, map[string]string{"range": "someday"}))
	if err == nil {
		t.Fatal("a period that means nothing was accepted")
	}
}

func TestOrgLeaveRemovesTheMemberAndEndsHerLeases(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	reg := orgRegistry(t, store, relay, usage.Ledger{})
	reviewJoin(t, store, reviewAna, organisation.RoleMember)
	grantAna(t, proxy)
	runOrg(t, reg, reviewAna, "leave", orgTestInput([]string{orgTestName}, nil))
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the member is still in the organisation after leaving")
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the departed member survived", left)
	}
}

func TestOrgRemoveRemovesTheMemberAndEndsHerLeases(t *testing.T) {
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	relay := shareTestRelay(t, shareTestConnection)
	proxy := relay.running()
	reg := orgRegistry(t, store, relay, usage.Ledger{})
	reviewJoin(t, store, reviewAna, organisation.RoleMember)
	grantAna(t, proxy)
	runOrg(t, reg, authz.LocalPrincipal, "remove", orgTestInput([]string{orgTestName, reviewAna}, nil))
	if _, ok := store.OrgRoleOf(orgTestName, reviewAna); ok {
		t.Fatal("the removed member is still in the organisation")
	}
	if left := proxy.RevokePerson(shareTestConnection, reviewAna); left != 0 {
		t.Fatalf("%d lease(s) of the removed member survived", left)
	}
	if kept := proxy.RevokeLease(shareTestConnection, "s1"); kept != 1 {
		t.Fatalf("the administrator's own lease ended %d times, want it to survive until revoked", kept)
	}
}

func TestStampUsageAttributesThePersonAndTheConnection(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	stored := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Person: "ana", Connection: shareTestConnection}

	stamped := stampUsage([]usage.Record{{Session: "alpha", Model: "opal", Cost: 1}}, st, stored, noTokenHeld)

	if stamped[0].Person != "ana" || stamped[0].Connection != shareTestConnection {
		t.Fatalf("stamped = %+v, want the session's person and connection", stamped[0])
	}
}

func renderedText(res contracts.Result, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
}
