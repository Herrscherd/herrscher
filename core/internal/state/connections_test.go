package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newConnectionState(t *testing.T) *State {
	t.Helper()
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddPerson(Person{ID: LocalPersonID, Name: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAConnectionRefusesAnIdentifierAlreadyTaken(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID}); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("a second add of the identifier must be refused, got %v", err)
	}
	if got := s.SnapshotConnections(); len(got) != 1 {
		t.Fatalf("connections = %+v, want the first one alone", got)
	}
}

func TestAConnectionOwnerMustBeARegisteredPerson(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "github:sam", Type: "github", Owner: "sam"}); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("an unknown owner must be refused, got %v", err)
	}
}

func TestOneDefaultPerOwnerAndTypeAfterDefaultMoves(t *testing.T) {
	s := newConnectionState(t)
	for _, id := range []string{"claude:max-1", "claude:max-2"} {
		if err := s.AddConnection(Connection{ID: id, Type: "claude", Owner: LocalPersonID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddConnection(Connection{ID: "github:perso", Type: "github", Owner: LocalPersonID, Default: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDefaultConnection("claude:max-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDefaultConnection("claude:max-2"); err != nil {
		t.Fatal(err)
	}
	defaults := make(map[string]bool)
	for _, c := range s.SnapshotConnections() {
		if c.Default {
			defaults[c.ID] = true
		}
	}
	if len(defaults) != 2 || !defaults["claude:max-2"] || !defaults["github:perso"] {
		t.Fatalf("defaults = %v, want claude:max-2 and github:perso, one per type", defaults)
	}
}

func TestSetDefaultOnAnUnknownConnectionIsRefused(t *testing.T) {
	s := newConnectionState(t)
	if _, err := s.SetDefaultConnection("claude:fantome"); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("err = %v, want ErrConnectionUnknown", err)
	}
}

func TestRemoveRefusesAConnectionALiveSessionUses(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	s.Sessions = append(s.Sessions, Session{Name: "revue", Connection: "claude:max-1"})
	if _, err := s.RemoveConnection("claude:max-1"); !errors.Is(err, ErrConnectionInUse) {
		t.Fatalf("err = %v, want ErrConnectionInUse", err)
	}
	if _, ok := s.FindConnection("claude:max-1"); !ok {
		t.Fatal("a connection in use must stay registered")
	}
}

func TestRemoveReportsWhetherTheConnectionWasThere(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	found, err := s.RemoveConnection("claude:max-1")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	found, err = s.RemoveConnection("claude:max-1")
	if err != nil || found {
		t.Fatalf("second remove: found=%v err=%v", found, err)
	}
}

func TestTouchWritesLastUsedAtMostOncePerMinute(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if err := s.TouchConnection("claude:max-1", start); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("claude:max-1", start.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.FindConnection("claude:max-1")
	if got.LastUsed == nil || !got.LastUsed.Equal(start) {
		t.Fatalf("lastUsed = %v, want the first touch %v", got.LastUsed, start)
	}
	if err := s.TouchConnection("claude:max-1", start.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, _ = s.FindConnection("claude:max-1")
	if !got.LastUsed.Equal(start.Add(2 * time.Minute)) {
		t.Fatalf("lastUsed = %v, want the touch after a minute", got.LastUsed)
	}
}

func TestConnectionsSurviveTheRoundTripWithoutAnySecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddPerson(Person{ID: LocalPersonID, Name: LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddConnection(Connection{ID: "github:perso", Type: "github", Owner: LocalPersonID, Default: true}); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := back.FindConnection("github:perso")
	if !ok || got.Type != "github" || got.Owner != LocalPersonID || !got.Default {
		t.Fatalf("connection = %+v, ok=%v", got, ok)
	}
}

func TestBindingASessionRecordsTheDefaultOfItsTypeAndGuardsItsRemoval(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID, Default: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSession(Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	connID, err := s.BindSessionConnection("revue", "claude", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if connID != "claude:max-1" {
		t.Fatalf("bound %q, want the default claude:max-1", connID)
	}
	if found, err := s.RemoveConnection("claude:max-1"); !errors.Is(err, ErrConnectionInUse) || found {
		t.Fatalf("removal of a bound connection gave found=%v err=%v, want ErrConnectionInUse", found, err)
	}
}

func TestBindingWithoutADefaultBindsNothing(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddSession(Session{Name: "revue", Vendor: "codex"}); err != nil {
		t.Fatal(err)
	}
	connID, err := s.BindSessionConnection("revue", "codex", time.Now())
	if err != nil || connID != "" {
		t.Fatalf("bind = %q, %v; want no connection and no error", connID, err)
	}
}

func TestBindingTouchesLastUsedAtMostOncePerMinute(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddConnection(Connection{ID: "claude:max-1", Type: "claude", Owner: LocalPersonID, Default: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSession(Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{first, first.Add(30 * time.Second)} {
		if _, err := s.BindSessionConnection("revue", "claude", at); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.FindConnection("claude:max-1")
	if got.LastUsed == nil || !got.LastUsed.Equal(first) {
		t.Fatalf("lastUsed = %v, want the first bind %v alone", got.LastUsed, first)
	}
	if _, err := s.BindSessionConnection("revue", "claude", first.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, _ = s.FindConnection("claude:max-1")
	if !got.LastUsed.Equal(first.Add(2 * time.Minute)) {
		t.Fatalf("lastUsed = %v, want it moved after a minute", got.LastUsed)
	}
}

func TestBindingAnUnknownSessionIsRefused(t *testing.T) {
	s := newConnectionState(t)
	if _, err := s.BindSessionConnection("fantome", "claude", time.Now()); !errors.Is(err, errNoSession) {
		t.Fatalf("err = %v, want errNoSession", err)
	}
}
