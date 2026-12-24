package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBoundToTheDefaultConnectionKeepsItUntilItCloses(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	createTestProfile(t, catalog, "max-2")
	st := connectionTestState(t)
	if err := st.SetDefaultConnection("testbackend:max-1", backendfixture.Kind, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "testbackend:max-1" {
		t.Fatalf("session connection = %q, want the default banyan:max-1", bound.Connection)
	}
	if err = st.SetDefaultConnection("testbackend:max-2", backendfixture.Kind, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	sess, _ = st.FindSession("revue")
	again, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if again.Connection != "testbackend:max-1" {
		t.Fatalf("session connection = %q after the default moved, want the bound banyan:max-1 kept", again.Connection)
	}
	if persisted, _ := st.FindSession("revue"); persisted.Connection != "testbackend:max-1" {
		t.Fatalf("persisted connection = %q, want banyan:max-1", persisted.Connection)
	}
}

func TestASessionBoundToAVanishedConnectionIsReported(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind, Connection: "testbackend:gone"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	_, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("binding to a vanished connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestResolvingASessionTouchesItsConnectionAtMostOncePerMinute(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	st := connectionTestState(t)
	if err := st.SetDefaultConnection("testbackend:max-1", backendfixture.Kind, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	first := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	if _, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, first); err != nil {
		t.Fatal(err)
	}
	if _, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, first.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := lastUsedOf(t, st, "testbackend:max-1"); !got.Equal(first) {
		t.Fatalf("lastUsed = %v, want %v: a second resolution within the minute must not write", got, first)
	}
	if _, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, first.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := lastUsedOf(t, st, "testbackend:max-1"); !got.Equal(first.Add(90 * time.Second)) {
		t.Fatalf("lastUsed = %v, want the resolution after a minute", got)
	}
}

func TestASessionWithNoDefaultOfItsTypeRunsWithoutAConnection(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: "otherkind"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil || bound.Connection != "" {
		t.Fatalf("bound = %q, %v; want no connection and no error", bound.Connection, err)
	}
}

func lastUsedOf(t *testing.T, st *state.State, connID string) time.Time {
	t.Helper()
	for _, mark := range st.SnapshotConnectionMarks() {
		if mark.ID == connID && mark.LastUsed != nil {
			return *mark.LastUsed
		}
	}
	t.Fatalf("no lastUsed mark for %s", connID)
	return time.Time{}
}

func TestASessionBoundToADeclaredConnectionBlocksItsRemoval(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultConnection("testbackend:work", backendfixture.Kind, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	if _, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now()); err != nil {
		t.Fatal(err)
	}
	err := removeConnection(clitext.NewMessages(), st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if !errors.Is(err, state.ErrConnectionInUse) || !strings.Contains(err.Error(), "revue") {
		t.Fatalf("remove of a bound declared connection gave %v, want ErrConnectionInUse naming the session revue", err)
	}
	if len(connectionRowsOf(t, catalog, st)) != 1 {
		t.Fatal("the bound declared connection must still be listed after the refused remove")
	}
}

func TestBindingAVendorSessionKeepsTheDefaultOfAConnectorType(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	addTestConnector(t, catalog, "perso", "herrscher-connector-token")
	createTestProfile(t, catalog, "max-1")
	st := connectionTestState(t)
	live := catalog.liveness(clitext.NewMessages())
	if err := st.SetDefaultConnection("testforge:perso", "testforge", live); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultConnection("testbackend:max-1", backendfixture.Kind, live); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	if _, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now()); err != nil {
		t.Fatal(err)
	}
	if st.DefaultConnection(state.LocalPersonID, "testforge", liveSetOf(t, catalog, st)) != "testforge:perso" {
		t.Fatal("a vendor session binding must not prune the default mark of a connector")
	}
}

func TestNoSessionBindsAConnectorConnection(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	addTestConnector(t, catalog, "perso", "herrscher-connector-token")
	st := connectionTestState(t)
	if _, err := defaultConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testforge:perso"})); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "" {
		t.Fatalf("session connection = %q with only a connector default, want none: no session binds a connector connection", bound.Connection)
	}
	if _, err = addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work", connDefaultParam: "true"})); err != nil {
		t.Fatal(err)
	}
	sess, _ = st.FindSession("revue")
	bound, err = bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "testbackend:work" {
		t.Fatalf("session connection = %q, want the banyan default: the vendor lookup must still work beside a connector default", bound.Connection)
	}
}
