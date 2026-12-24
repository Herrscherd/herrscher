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
	text, err := connectionLogRendered(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(true))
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
	text, err := connectionLogRendered(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, shareTestConnection) {
		t.Fatalf("grouped log = %q, want the connection heading", text)
	}
}

func TestGroupedLogRefusesAConnectionWithoutTheManageRight(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	relay := shareTestRelay(t, shareTestConnection)
	input := contracts.Input{Args: map[string]string{connRefParam: shareTestConnection, connGroupParam: "true"}}
	_, err := connectionLogRendered(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, input)
	if !errors.Is(err, errConnectionLogRight) {
		t.Fatalf("err = %v, want errConnectionLogRight", err)
	}
	requireAccessRefusedNotice(t, err)
}

func TestGroupedLogWithoutAReferenceListsOnlyTheConnectionTheCallerManages(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	addShareTestConnectionOwnedBy(t, store, connectionLogOtherTestConnection, "ana")
	relay := shareTestRelay(t, shareTestConnection, connectionLogOtherTestConnection)
	text, err := connectionLogRendered(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(true))
	if err != nil {
		t.Fatal(err)
	}
	var groups []connectionLogGroup
	if err := json.Unmarshal([]byte(text), &groups); err != nil {
		t.Fatalf("grouped log is not a JSON array: %v (%q)", err, text)
	}
	if len(groups) != 1 || groups[0].Connection != connectionLogOtherTestConnection {
		t.Fatalf("groups = %+v, want only the connection the caller manages", groups)
	}
}

func TestGroupedLogWithoutAManagedConnectionSaysSo(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	relay := shareTestRelay(t, shareTestConnection)
	_, err := connectionLogRendered(principalCtx(t, "ana"), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, groupedLogInput(false))
	if !errors.Is(err, errConnectionLogNone) {
		t.Fatalf("err = %v, want errConnectionLogNone", err)
	}
}

func requireAccessRefusedNotice(t *testing.T, err error) {
	t.Helper()
	noticed, ok := errors.AsType[contracts.NoticeError](localizedConnectionRight(clitext.NewMessages(), i18n.English, err))
	if !ok {
		t.Fatalf("err = %v, want a refusal that carries a contract notice", err)
	}
	if got := noticed.Notice().Code; got != contracts.CodeAccessRefused {
		t.Fatalf("notice code = %v, want CodeAccessRefused", got)
	}
}
