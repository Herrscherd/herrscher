package host

import (
	"net/http"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const connectionLeafMainTestConnection = "testbackend:main"

func connectionLeafRun(t *testing.T, reg *cli.Registry, who, verb string, input command.Input) string {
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

func connectionRowDefault(rows []connection.Listed, id string) (bool, bool) {
	for index := range rows {
		if rows[index].ID == id {
			return rows[index].Default, true
		}
	}
	return false, false
}

func TestConnectionListLeafShowsTheDeclaredConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, nil)
	text := connectionLeafRun(t, reg, authz.LocalPrincipal, "list", command.Input{})
	if !strings.Contains(text, shareTestConnection) {
		t.Fatalf("list %q does not show %s", text, shareTestConnection)
	}
}

func TestConnectionAddLeafDeclaresTheConnectionForItsOwner(t *testing.T) {
	store := shareTestStore(t)
	catalog := connectionTestCatalog(t)
	reg := connectionTestRegistry(t, store, catalog, &relay.Hub{}, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "add", command.Input{Args: map[string]string{"ref": shareTestConnection, "owner": "ana"}})
	rows := connectionRowsOf(t, catalog, store)
	if len(rows) != 1 || rows[0].ID != shareTestConnection || rows[0].Owner != "ana" {
		t.Fatalf("rows = %+v, want %s owned by ana", rows, shareTestConnection)
	}
}

func TestConnectionRemoveLeafForgetsTheConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	catalog := connectionTestCatalog(t)
	leases, _ := shareTestRelay(t)
	reg := connectionTestRegistry(t, store, catalog, leases, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "remove", command.Input{Args: map[string]string{"ref": shareTestConnection}})
	if rows := connectionRowsOf(t, catalog, store); len(rows) != 0 {
		t.Fatalf("rows = %+v after remove, want none", rows)
	}
}

func TestConnectionRevokeLeafEndsTheLeasesOfTheSession(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	leases, proxy := shareTestRelay(t)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), leases, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "revoke", command.Input{Args: map[string]string{"ref": shareTestConnection, "session": "s1"}})
	if left := proxy.RevokeSession("s1"); left != 0 {
		t.Fatalf("%d lease(s) of session s1 survived the revoke", left)
	}
}

func TestConnectionDefaultLeafMakesTheConnectionTheDefault(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := store.AddDeclaredConnection(connectionLeafMainTestConnection, "testbackend", authz.LocalPersonID, true, live); err != nil {
		t.Fatal(err)
	}
	catalog := connectionTestCatalog(t)
	reg := connectionTestRegistry(t, store, catalog, &relay.Hub{}, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "default", command.Input{Args: map[string]string{"ref": shareTestConnection}})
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
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "move", orgTestInput([]string{shareTestConnection}, map[string]string{"to": organisation.Owner(orgTestName)}))
	if org, isOrg := organisation.OfOwner(store.ConnectionOwner(shareTestConnection)); !isOrg || org != orgTestName {
		t.Fatalf("owner of %s = %q, want organisation %s", shareTestConnection, store.ConnectionOwner(shareTestConnection), orgTestName)
	}
}

func TestConnectionShareLeafGrantsTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "share", command.Input{Rest: []string{shareTestConnection, reviewAna}})
	if _, held := store.ShareOf(shareTestConnection, reviewAna); !held {
		t.Fatalf("share leaves no share of %s on %s", reviewAna, shareTestConnection)
	}
}

func TestConnectionUnshareLeafRemovesTheShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	leases, _ := shareTestRelay(t)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), leases, nil)
	connectionLeafRun(t, reg, authz.LocalPrincipal, "unshare", command.Input{Rest: []string{shareTestConnection, reviewAna}})
	if _, held := store.ShareOf(shareTestConnection, reviewAna); held {
		t.Fatalf("the share of %s on %s survived unshare", reviewAna, shareTestConnection)
	}
}

func TestConnectionRequestLeafLeavesAPendingQuestionForTheOwner(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	rig := newAccessRig(t, store)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, rig.access)
	connectionLeafRun(t, reg, reviewAna, "request", command.Input{Rest: []string{shareTestConnection}})
	question := rig.question(t)
	if question.Connection != shareTestConnection || question.Person != reviewAna {
		t.Fatalf("pending question = %s for %s, want %s for %s", question.Connection, question.Person, shareTestConnection, reviewAna)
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
	leases := relay.New(nil, journal)
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), leases, nil)
	text := connectionLeafRun(t, reg, authz.LocalPrincipal, "log", command.Input{JSON: true, Args: map[string]string{"ref": shareTestConnection}})
	if !strings.Contains(text, "/connection-leaf-log") {
		t.Fatalf("log %q does not render the recorded call", text)
	}
}
