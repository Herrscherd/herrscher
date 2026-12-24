package host

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func TestGroupedLogCapsTheRecordsAcrossConnections(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	addShareTestConnectionOwnedBy(t, store, connectionLogOtherTestConnection, state.LocalPersonID)
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, connection := range []string{shareTestConnection, connectionLogOtherTestConnection} {
		for range connectionLogMaximum {
			call := keyproxy.Call{Method: http.MethodPost, Path: "/bulk", Connection: connection, Outcome: keyproxy.OutcomeDone, Status: http.StatusOK, Level: contracts.LevelWrite}
			if _, err = journal.Append(connection, call); err != nil {
				t.Fatal(err)
			}
		}
	}
	relay := &relayHub{}
	relay.attach(nil, journal)
	input := contracts.Input{JSON: true, Args: map[string]string{connGroupParam: "true", connLimitParam: strconv.Itoa(connectionLogMaximum)}}
	text, err := connectionLogRendered(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, store, input)
	if err != nil {
		t.Fatal(err)
	}
	var groups []connectionLogGroup
	if err := json.Unmarshal([]byte(text), &groups); err != nil {
		t.Fatalf("grouped log is not a JSON array: %v", err)
	}
	total := 0
	for _, group := range groups {
		total += len(group.Calls)
	}
	if len(groups) != 2 || total != connectionLogMaximum {
		t.Fatalf("grouped log holds %d records in %d groups, want %d records across both connections", total, len(groups), connectionLogMaximum)
	}
	if !groups[1].Truncated || len(groups[1].Calls) != 0 {
		t.Fatalf("connection past the global cap = %+v, want it marked truncated with no calls", groups[1])
	}
}
