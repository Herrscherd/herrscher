package host

import (
	"net/http"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const connectionLeafMainTestConnection = "testbackend:main"

func connectionLeafSessions() *sessionTable {
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	return accessTestSessions(&clock)
}

func connectionLeafRegistry(t *testing.T, store *state.State, relay *relayHub, sessions *sessionTable) (*cli.Registry, connectionCatalog) {
	t.Helper()
	catalog := connectionTestCatalog(t, "")
	reg := cli.NewRegistry(clitext.NewMessages())
	family := connectionFamily{
		messages:    clitext.NewMessages(),
		cliMessages: clitext.NewMessages(),
		lang:        func() i18n.Language { return i18n.English },
		store:       store,
		catalog:     catalog,
		relay:       relay,
		sessions:    sessions,
		secrets:     consoleSecrets(),
		tokens:      defaultConnectionTokens(),
	}
	if err := mountConnectionFamily(reg, family); err != nil {
		t.Fatal(err)
	}
	return reg, catalog
}

func connectionLeafRun(t *testing.T, reg *cli.Registry, who, verb string, input contracts.Input) string {
	t.Helper()
	res, err := reg.Run(principalCtx(t, who), []string{nsConnection, verb}, input)
	if err != nil {
		t.Fatalf("connection %s as %s: %v", verb, who, err)
	}
	text, err := cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
	if err != nil {
		t.Fatalf("connection %s as %s: rendering: %v", verb, who, err)
	}
	return text
}

func connectionRowDefault(rows []connectionRow, id string) (bool, bool) {
	for _, row := range rows {
		if row.ID == id {
			return row.Default, true
		}
	}
	return false, false
}

func TestConnectionListLeafShowsTheDeclaredConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	reg, _ := connectionLeafRegistry(t, store, &relayHub{}, connectionLeafSessions())
	text := connectionLeafRun(t, reg, authz.LocalPrincipal, "list", contracts.Input{})
	if !strings.Contains(text, shareTestConnection) {
		t.Fatalf("list %q does not show %s", text, shareTestConnection)
	}
}

func TestConnectionAddLeafDeclaresTheConnectionForItsOwner(t *testing.T) {
	store := shareTestStore(t)
	reg, catalog := connectionLeafRegistry(t, store, &relayHub{}, connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "add", connectionInput(map[string]string{connRefParam: shareTestConnection, connOwnerParam: "ana"}))
	rows := connectionRowsOf(t, catalog, store)
	if len(rows) != 1 || rows[0].ID != shareTestConnection || rows[0].Owner != "ana" {
		t.Fatalf("rows = %+v, want %s owned by ana", rows, shareTestConnection)
	}
}

func TestConnectionRemoveLeafForgetsTheConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	reg, catalog := connectionLeafRegistry(t, store, shareTestRelay(t, shareTestConnection), connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "remove", connectionInput(map[string]string{connRefParam: shareTestConnection}))
	if rows := connectionRowsOf(t, catalog, store); len(rows) != 0 {
		t.Fatalf("rows = %+v after remove, want none", rows)
	}
}

func TestConnectionRevokeLeafEndsTheLeasesOfTheSession(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	relay := shareTestRelay(t, shareTestConnection)
	reg, _ := connectionLeafRegistry(t, store, relay, connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "revoke", connectionInput(map[string]string{connRefParam: shareTestConnection, connSessionParam: "s1"}))
	if left := relay.running().RevokeSession("s1"); left != 0 {
		t.Fatalf("%d lease(s) of session s1 survived the revoke", left)
	}
}

func TestConnectionDefaultLeafMakesTheConnectionTheDefault(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := store.AddDeclaredConnection(connectionLeafMainTestConnection, "testbackend", state.LocalPersonID, true, live); err != nil {
		t.Fatal(err)
	}
	reg, catalog := connectionLeafRegistry(t, store, &relayHub{}, connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "default", connectionInput(map[string]string{connRefParam: shareTestConnection}))
	rows := connectionRowsOf(t, catalog, store)
	if isDefault, found := connectionRowDefault(rows, shareTestConnection); !found || !isDefault {
		t.Fatalf("rows = %+v, want %s to be the default", rows, shareTestConnection)
	}
	if isDefault, _ := connectionRowDefault(rows, connectionLeafMainTestConnection); isDefault {
		t.Fatalf("rows = %+v, want %s to lose the default", rows, connectionLeafMainTestConnection)
	}
}

func TestConnectionMoveLeafMovesTheConnectionToTheOrganisation(t *testing.T) {
	store := orgTestStore(t)
	reg, _ := connectionLeafRegistry(t, store, &relayHub{}, connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "move", orgTestInput([]string{shareTestConnection}, map[string]string{orgToParam: state.OrgOwner(orgTestName)}))
	if org, isOrg := state.OrgOfOwner(store.ConnectionOwner(shareTestConnection)); !isOrg || org != orgTestName {
		t.Fatalf("owner of %s = %q, want organisation %s", shareTestConnection, store.ConnectionOwner(shareTestConnection), orgTestName)
	}
}

func TestConnectionShareLeafGrantsTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	reg, _ := connectionLeafRegistry(t, store, &relayHub{}, connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "share", contracts.Input{Rest: []string{shareTestConnection, reviewAna}})
	if _, held := store.ShareOf(shareTestConnection, reviewAna); !held {
		t.Fatalf("share leaves no share of %s on %s", reviewAna, shareTestConnection)
	}
}

func TestConnectionUnshareLeafRemovesTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	reg, _ := connectionLeafRegistry(t, store, shareTestRelay(t, shareTestConnection), connectionLeafSessions())
	connectionLeafRun(t, reg, authz.LocalPrincipal, "unshare", contracts.Input{Rest: []string{shareTestConnection, reviewAna}})
	if _, held := store.ShareOf(shareTestConnection, reviewAna); held {
		t.Fatalf("the share of %s on %s survived unshare", reviewAna, shareTestConnection)
	}
}

func TestConnectionRequestLeafLeavesAPendingQuestionForTheOwner(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	sessions := connectionLeafSessions()
	reg, _ := connectionLeafRegistry(t, store, &relayHub{}, sessions)
	connectionLeafRun(t, reg, reviewAna, "request", contracts.Input{Rest: []string{shareTestConnection}})
	question := accessTestPending(t, sessions)
	if question.connection != shareTestConnection || question.person != reviewAna {
		t.Fatalf("pending question = %s for %s, want %s for %s", question.connection, question.person, shareTestConnection, reviewAna)
	}
}

func TestConnectionLogLeafRendersTheRecordedCalls(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	call := keyproxy.Call{Method: http.MethodPost, Path: "/connection-leaf-log", Connection: shareTestConnection, Outcome: keyproxy.OutcomeDone, Status: http.StatusOK, Level: contracts.LevelWrite}
	if _, err := journal.Append(shareTestConnection, call); err != nil {
		t.Fatal(err)
	}
	relay := &relayHub{}
	relay.attach(nil, journal)
	reg, _ := connectionLeafRegistry(t, store, relay, connectionLeafSessions())
	text := connectionLeafRun(t, reg, authz.LocalPrincipal, "log", contracts.Input{JSON: true, Args: map[string]string{connRefParam: shareTestConnection}})
	if !strings.Contains(text, "/connection-leaf-log") {
		t.Fatalf("log %q does not render the recorded call", text)
	}
}
