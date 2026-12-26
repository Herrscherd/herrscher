package relay_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	work  = "testbackend:work"
	other = "testbackend:other"
	ana   = "ana"
	bob   = "bob"
)

func runningHub(t *testing.T) (*relay.Hub, *keyproxy.Proxy) {
	t.Helper()
	pool := config.ProviderKeys{Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}}
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{backendfixture.Provider: pool}}
	loader := keyproxy.Loader{Vault: func(context.Context, string) (string, error) { return "real-value", nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatalf("keyproxy.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := proxy.Close(context.Background()); closeErr != nil {
			t.Errorf("close key proxy: %v", closeErr)
		}
	})
	hub := &relay.Hub{}
	hub.Attach(proxy, nil)
	return hub, proxy
}

func lend(t *testing.T, proxy *keyproxy.Proxy, connID, session, person string) {
	t.Helper()
	route := keyproxy.Route{Upstream: &url.URL{Scheme: "https", Host: "upstream.example"}}
	if _, err := proxy.Grant(route, keyproxy.Lease{Connection: connID, Session: session, Person: person, Level: contracts.LevelAdmin, TTL: time.Hour}); err != nil {
		t.Fatalf("Grant: %v", err)
	}
}

func requireEnded(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s ended %d grants, want %d", what, got, want)
	}
}

func TestRevokeByConnectionEndsOnlyItsGrants(t *testing.T) {
	hub, proxy := runningHub(t)
	lend(t, proxy, work, "s1", ana)
	lend(t, proxy, work, "s2", ana)
	lend(t, proxy, other, "s1", ana)
	requireEnded(t, "revoke by connection", hub.Revoke(work, ""), 2)
	requireEnded(t, "second revoke", hub.Revoke(work, ""), 0)
	requireEnded(t, "the other connection", hub.Revoke(other, ""), 1)
}

func TestRevokeBySessionEndsOnlyThatSessionsGrants(t *testing.T) {
	hub, proxy := runningHub(t)
	lend(t, proxy, work, "s1", ana)
	lend(t, proxy, other, "s1", ana)
	lend(t, proxy, work, "s2", ana)
	requireEnded(t, "revoke by session", hub.Revoke("", "s1"), 2)
	requireEnded(t, "session s2", hub.Revoke(work, "s2"), 1)
}

func TestRevokeByPersonEndsOnlyTheirGrantsOnTheConnection(t *testing.T) {
	hub, proxy := runningHub(t)
	lend(t, proxy, work, "s1", ana)
	lend(t, proxy, work, "s2", bob)
	lend(t, proxy, other, "s1", ana)
	requireEnded(t, "revoke by person", hub.RevokePerson(work, ana), 1)
	hub.RevokeConnection(work)
	requireEnded(t, "the connection already revoked", hub.Revoke(work, ""), 0)
	requireEnded(t, "the other connection", hub.Revoke(other, ""), 1)
}

func TestAHubWithoutProxyHasNothingToEndOrRead(t *testing.T) {
	hub := &relay.Hub{}
	hub.RenewSession("s1")
	hub.RevokeConnection(work)
	requireEnded(t, "revoke", hub.Revoke(work, ""), 0)
	requireEnded(t, "revoke by person", hub.RevokePerson(work, ana), 0)
	calls := relay.NewCalls(hub)
	records, skipped, err := calls.Read(work, 10)
	if err != nil || len(records) != 0 || skipped != 0 {
		t.Fatalf("Read = %v, %d, %v; want nothing", records, skipped, err)
	}
	if found, err := calls.HasCalls(work); err != nil || found {
		t.Fatalf("HasCalls = %v, %v; want none", found, err)
	}
	if lines, err := calls.SkippedLines(work); err != nil || lines != 0 {
		t.Fatalf("SkippedLines = %d, %v; want none", lines, err)
	}
}

func TestARecordedCallIsReadBackOnceTheJournalIsAttached(t *testing.T) {
	_, store := openJournal(t)
	hub := &relay.Hub{}
	calls := relay.NewCalls(hub)
	if logged := record(store); logged != "" {
		t.Fatalf("log = %q, want a silent write", logged)
	}
	hub.Attach(nil, store)
	records, skipped, err := calls.Read(work, 10)
	if err != nil || skipped != 0 {
		t.Fatalf("Read skipped %d, %v; want a clean read", skipped, err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %q, want the recorded call alone", records)
	}
	var call keyproxy.Call
	if err := json.Unmarshal(records[0], &call); err != nil {
		t.Fatal(err)
	}
	if call.Connection != work || call.Path != "/probe" || call.Level != contracts.LevelRead {
		t.Fatalf("call = %+v, want the recorded call", call)
	}
	if found, err := calls.HasCalls(work); err != nil || !found {
		t.Fatalf("HasCalls = %v, %v; want the recorded call", found, err)
	}
	if found, err := calls.HasCalls(other); err != nil || found {
		t.Fatalf("HasCalls of another connection = %v, %v; want none", found, err)
	}
}

func TestTheRecorderWarnsWhenRotationIsDeferred(t *testing.T) {
	dir, store := openJournal(t)
	type padded struct {
		Padding string `json:"padding"`
	}
	if _, err := store.Append(work, padded{Padding: strings.Repeat("x", 1<<20)}); err != nil {
		t.Fatal(err)
	}
	blockRotation(t, dir)
	requireWarning(t, record(store), "connection journal rotation deferred")
}

func TestTheRecorderWarnsWhenTheWriteFails(t *testing.T) {
	dir, store := openJournal(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	requireWarning(t, record(store), "connection journal write failed")
}

func openJournal(t *testing.T) (string, *connlog.Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := connlog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, store
}

func record(store *connlog.Store) string {
	var logs bytes.Buffer
	relay.NewRecorder(store, slog.New(slog.NewTextHandler(&logs, nil))).Record(keyproxy.Call{Connection: work, Method: "GET", Path: "/probe", Level: contracts.LevelRead})
	return logs.String()
}

func requireWarning(t *testing.T, logged, warning string) {
	t.Helper()
	if !strings.Contains(logged, warning) {
		t.Fatalf("log = %q, want the warning %q", logged, warning)
	}
	if !strings.Contains(logged, "connection="+work) {
		t.Fatalf("log = %q, want the warning to name connection %s", logged, work)
	}
}

func blockRotation(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("journal directory holds %d entries, want the single journal", len(entries))
	}
	if err := os.Mkdir(filepath.Join(dir, entries[0].Name()+".1"), 0o700); err != nil {
		t.Fatal(err)
	}
}
