package host

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBoundToTheDefaultConnectionKeepsItUntilItCloses(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	createTestProfile(t, catalog, "claude", "max-2")
	st := connectionTestState(t)
	if err := st.SetDefaultConnection("claude:max-1", "claude", liveSetOf(t, catalog)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(newHostMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "claude:max-1" {
		t.Fatalf("session connection = %q, want the default claude:max-1", bound.Connection)
	}
	if err := st.SetDefaultConnection("claude:max-2", "claude", liveSetOf(t, catalog)); err != nil {
		t.Fatal(err)
	}
	sess, _ = st.FindSession("revue")
	again, err := bindSessionConnection(newHostMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if again.Connection != "claude:max-1" {
		t.Fatalf("session connection = %q after the default moved, want the bound claude:max-1 kept", again.Connection)
	}
	if persisted, _ := st.FindSession("revue"); persisted.Connection != "claude:max-1" {
		t.Fatalf("persisted connection = %q, want claude:max-1", persisted.Connection)
	}
}

func TestASessionBoundToAVanishedConnectionIsReported(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "claude", Connection: "claude:gone"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	_, err := bindSessionConnection(newHostMessages(), st, catalog, sess, time.Now())
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("binding to a vanished connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestResolvingASessionTouchesItsConnectionAtMostOncePerMinute(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	st := connectionTestState(t)
	if err := st.SetDefaultConnection("claude:max-1", "claude", liveSetOf(t, catalog)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	first := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	if _, err := bindSessionConnection(newHostMessages(), st, catalog, sess, first); err != nil {
		t.Fatal(err)
	}
	if _, err := bindSessionConnection(newHostMessages(), st, catalog, sess, first.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := lastUsedOf(t, st, "claude:max-1"); !got.Equal(first) {
		t.Fatalf("lastUsed = %v, want %v: a second resolution within the minute must not write", got, first)
	}
	if _, err := bindSessionConnection(newHostMessages(), st, catalog, sess, first.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := lastUsedOf(t, st, "claude:max-1"); !got.Equal(first.Add(90 * time.Second)) {
		t.Fatalf("lastUsed = %v, want the resolution after a minute", got)
	}
}

func TestASessionWithNoDefaultOfItsTypeRunsWithoutAConnection(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "codex"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(newHostMessages(), st, catalog, sess, time.Now())
	if err != nil || bound.Connection != "" {
		t.Fatalf("bound = %q, %v; want no connection and no error", bound.Connection, err)
	}
}

func liveSetOf(t *testing.T, catalog connectionCatalog) map[string]bool {
	t.Helper()
	entries, err := catalog.vendorEntries(newHostMessages())
	if err != nil {
		t.Fatal(err)
	}
	return liveConnections(entries)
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
