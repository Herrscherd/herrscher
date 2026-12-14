package host

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const connectionLogOtherTestConnection = "testbackend:play"

func groupedLogInput(asJSON bool) contracts.Input {
	return contracts.Input{JSON: asJSON, Args: map[string]string{connGroupParam: "true"}}
}

func TestGroupedLogWithoutAConnectionListsEachManagedConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	addShareTestConnectionOwnedBy(t, store, connectionLogOtherTestConnection, state.LocalPersonID)
	relay := shareTestRelay(t, shareTestConnection, connectionLogOtherTestConnection)
	text, err := connectionLogText(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(true))
	if err != nil {
		t.Fatal(err)
	}
	var groups []connectionLogGroup
	if err := json.Unmarshal([]byte(text), &groups); err != nil {
		t.Fatalf("grouped log is not a JSON array: %v (%q)", err, text)
	}
	if len(groups) != 2 || groups[0].Connection != connectionLogOtherTestConnection || groups[1].Connection != shareTestConnection {
		t.Fatalf("groups = %+v, want the two connections sorted", groups)
	}
}

func TestGroupedLogTextHeadsEachConnection(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	relay := shareTestRelay(t, shareTestConnection)
	text, err := connectionLogText(principalCtx(t, authz.LocalPrincipal), newHostMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, shareTestConnection) {
		t.Fatalf("grouped log = %q, want the connection heading", text)
	}
}

func TestGroupedLogRefusesAConnectionWithoutTheManageRight(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, string(contracts.LevelRead))
	relay := shareTestRelay(t, shareTestConnection)
	input := contracts.Input{Args: map[string]string{connRefParam: shareTestConnection, connGroupParam: "true"}}
	_, err := connectionLogText(principalCtx(t, "ana"), newHostMessages(), clitext.NewMessages(), i18n.English, relay, store, input)
	if !errors.Is(err, errConnectionLogRight) {
		t.Fatalf("err = %v, want errConnectionLogRight", err)
	}
}
