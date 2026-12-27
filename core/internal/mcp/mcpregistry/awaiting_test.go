package mcpregistry

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func awaitedBy(t *testing.T, person string, records ...mcp.Record) []string {
	t.Helper()
	keyring.MockInit()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers(records); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	for idx := range records {
		if err := store.SetMCPDefaultUse(records[idx].Name, true); err != nil {
			t.Fatalf("SetMCPDefaultUse: %v", err)
		}
	}
	catalog := NewCatalog(store, NewKeeperWithClient(t.TempDir(), nil))
	return catalog.AwaitingSignIn(t.Context(), Holder{Person: person, Scope: Scope{Session: "alpha"}})
}

func remoteServer(owner string, change func(*mcp.Record)) mcp.Record {
	record := mcp.Record{Name: "agenda", Transport: "http", URL: "https://agenda.example/mcp", Owner: owner, OAuth: &mcp.OAuth{ClientID: "client"}, Status: mcp.StatusPending}
	change(&record)
	return record
}

func TestASessionWaitsOnlyForTheServersItsPersonCanSignInTo(t *testing.T) {
	const person = "alex"
	expired := func(record *mcp.Record) { record.Cause = CauseOAuthExpired }
	withoutOAuth := func(status mcp.Status, cause string) func(*mcp.Record) {
		return func(record *mcp.Record) { record.OAuth, record.Cause, record.Status = nil, cause, status }
	}
	for _, tc := range []struct {
		name   string
		person string
		server mcp.Record
		waits  bool
	}{
		{name: "expired sign in", person: person, server: remoteServer(person, expired), waits: true},
		{name: "expired sign in of the operator", person: authz.LocalPersonID, server: remoteServer("", expired), waits: true},
		{name: "no token yet", person: person, server: remoteServer(person, func(*mcp.Record) {}), waits: true},
		{name: "server of another person", person: person, server: remoteServer("sam", expired)},
		{name: "pending without OAuth", person: authz.LocalPersonID, server: remoteServer("", withoutOAuth(mcp.StatusPending, ""))},
		{name: "connected without OAuth", person: authz.LocalPersonID, server: remoteServer("", withoutOAuth(mcp.StatusConnected, ""))},
		{name: "unreachable without OAuth", person: authz.LocalPersonID, server: remoteServer("", withoutOAuth(mcp.StatusFailed, "unreachable"))},
		{name: "provider that does not answer", person: authz.LocalPersonID, server: remoteServer("", func(record *mcp.Record) {
			record.Cause, record.Status = CauseOAuthUnavailable, mcp.StatusFailed
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := awaitedBy(t, tc.person, tc.server); (len(got) == 1) != tc.waits || len(got) > 1 {
				t.Fatalf("waits for %q, want waiting = %t", got, tc.waits)
			}
		})
	}
}

func TestEveryServerStillToSignInIsNamed(t *testing.T) {
	expired := func(name string) mcp.Record {
		return remoteServer("alex", func(record *mcp.Record) { record.Name, record.Cause = name, CauseOAuthExpired })
	}
	got := awaitedBy(t, "alex", expired("agenda"), expired("cedar"))
	slices.Sort(got)
	if !slices.Equal(got, []string{"agenda", "cedar"}) {
		t.Fatalf("waits for %q, want both servers", got)
	}
}
