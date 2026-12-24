package host

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const orgUsagePersonalConnection = "testbackend:perso"

func orgUsageFixture(t *testing.T) (*state.State, *usageSource) {
	t.Helper()
	store := orgTestStore(t)
	if err := store.MoveConnectionToOrg(shareTestConnection, orgTestName); err != nil {
		t.Fatal(err)
	}
	orgTestInvite(t, store, "member-token", time.Now().Add(time.Hour))
	if _, _, err := store.AcceptInvite(state.InviteDigest("member-token"), "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	ledger := usage.Ledger{Dir: t.TempDir(), Now: time.Now}
	now := time.Now()
	records := []usage.Record{
		{Time: now, Session: "alpha", Person: state.LocalPersonID, Connection: shareTestConnection, In: 100, Out: 10, Cost: 2},
		{Time: now, Session: "beta", Person: "ana", Connection: shareTestConnection, In: 40, Out: 4, Cost: 1},
		{Time: now, Session: "gamma", Person: "ana", Connection: orgUsagePersonalConnection, In: 999, Out: 9, Cost: 50},
	}
	if err := ledger.Append(t.Context(), records); err != nil {
		t.Fatal(err)
	}
	return store, &usageSource{ledger: ledger}
}

func orgUsageRun(t *testing.T, store *state.State, source *usageSource, person string, args map[string]string) (string, error) {
	t.Helper()
	res, err := orgUsage(principalCtx(t, person), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, source, orgTestInput([]string{orgTestName}, args))
	return cli.Render(clitext.NewMessages(), res, err, false, i18n.English)
}

func TestOrgUsageAnAdministratorSeesEachConnectionAndMember(t *testing.T) {
	store, source := orgUsageFixture(t)
	text, err := orgUsageRun(t, store, source, state.LocalPersonID, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"connection " + shareTestConnection + ": 2 calls", "member " + state.LocalPersonID + ": 1 calls", "member ana: 1 calls"} {
		if !strings.Contains(text, want) {
			t.Errorf("admin reply %q lacks %q", text, want)
		}
	}
	if strings.Contains(text, orgUsagePersonalConnection) {
		t.Errorf("admin reply %q names a connection outside the organisation", text)
	}
}

func TestOrgUsageAMemberSeesOnlyTheirOwnLine(t *testing.T) {
	store, source := orgUsageFixture(t)
	text, err := orgUsageRun(t, store, source, "ana", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "member ana: 1 calls") {
		t.Errorf("member reply %q lacks their own line", text)
	}
	if strings.Contains(text, state.LocalPersonID) || strings.Contains(text, "connection ") {
		t.Errorf("member reply %q shows other members or connections", text)
	}
}

func TestOrgUsageAMemberAskingAboutAnotherRefusesAndNamesTheAdminRole(t *testing.T) {
	store, source := orgUsageFixture(t)
	_, err := orgUsageRun(t, store, source, "ana", map[string]string{orgMemberParam: state.LocalPersonID})
	if !errors.Is(err, state.ErrOrgRole) {
		t.Fatalf("err = %v, want state.ErrOrgRole", err)
	}
	if !strings.Contains(err.Error(), "admin") {
		t.Errorf("refusal %q does not name the required role admin", err)
	}
}

func TestOrgUsageAMemberMayAskForThemselves(t *testing.T) {
	store, source := orgUsageFixture(t)
	text, err := orgUsageRun(t, store, source, "ana", map[string]string{orgMemberParam: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "member ana: 1 calls") {
		t.Errorf("reply %q lacks their own line", text)
	}
}

func TestOrgUsageAnAdministratorFiltersOneMember(t *testing.T) {
	store, source := orgUsageFixture(t)
	text, err := orgUsageRun(t, store, source, state.LocalPersonID, map[string]string{orgMemberParam: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "member "+state.LocalPersonID+":") || !strings.Contains(text, "member ana: 1 calls") {
		t.Errorf("filtered reply %q does not show ana alone", text)
	}
}

func TestOrgUsageStrangerIsRefused(t *testing.T) {
	store, source := orgUsageFixture(t)
	if _, err := orgUsageRun(t, store, source, "carol", nil); !errors.Is(err, state.ErrOrgNotMember) {
		t.Fatalf("err = %v, want state.ErrOrgNotMember", err)
	}
}

func TestOrgUsageWithNothingRecordedSaysSo(t *testing.T) {
	store := orgTestStore(t)
	source := &usageSource{ledger: usage.Ledger{Dir: t.TempDir(), Now: time.Now}}
	text, err := orgUsageRun(t, store, source, state.LocalPersonID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text == "" || strings.Contains(text, "connection ") {
		t.Errorf("empty reply = %q, want the empty message only", text)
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
