package state

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func accessGrantsNow() time.Time { return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC) }

func TestAOnceGrantOfAnotherLevelDoesNotReplaceIt(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, level := range []contracts.Level{contracts.LevelRead, contracts.LevelWrite} {
		if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: "ana", Kind: connection.GrantOnce, Level: level, Expires: accessGrantsNow().Add(time.Hour)}, accessGrantsNow()); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.AccessGrants) != 2 {
		t.Fatalf("grants = %+v, want one once grant per level", s.AccessGrants)
	}
	if _, spent, err := s.TakeOnceGrant("banyan:max-1", "ana", contracts.LevelRead, accessGrantsNow()); err != nil || !spent {
		t.Fatalf("the read grant was replaced: spent=%v err=%v", spent, err)
	}
	if _, spent, err := s.TakeOnceGrant("banyan:max-1", "ana", contracts.LevelWrite, accessGrantsNow()); err != nil || !spent {
		t.Fatalf("the write grant was lost: spent=%v err=%v", spent, err)
	}
}

func TestAOnceGrantOfTheSameLevelReplacesTheEarlierOne(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, expires := range []time.Duration{time.Hour, 2 * time.Hour} {
		if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: "ana", Kind: connection.GrantOnce, Level: contracts.LevelRead, Expires: accessGrantsNow().Add(expires)}, accessGrantsNow()); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.AccessGrants) != 1 || !s.AccessGrants[0].Expires.Equal(accessGrantsNow().Add(2*time.Hour)) {
		t.Fatalf("grants = %+v, want the later once grant alone", s.AccessGrants)
	}
}

func TestExpiredGrantsAreDroppedWhenGrantsAreWrittenAndWhenLoaded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: "ana", Kind: connection.GrantOnce, Level: contracts.LevelRead, Expires: accessGrantsNow().Add(time.Hour)}, accessGrantsNow()); err != nil {
		t.Fatal(err)
	}
	later := accessGrantsNow().Add(2 * time.Hour)
	farFuture := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: "bob", Kind: connection.GrantDenied, Expires: farFuture}, later); err != nil {
		t.Fatal(err)
	}
	if len(s.AccessGrants) != 1 || s.AccessGrants[0].Person != "bob" {
		t.Fatalf("grants after a write = %+v, want only bob's denial", s.AccessGrants)
	}

	s.AccessGrants = append(s.AccessGrants, connection.Grant{Connection: "banyan:max-1", Person: "old", Kind: connection.GrantDenied, Expires: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err := s.saveLocked(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.AccessGrants) != 1 || loaded.AccessGrants[0].Person != "bob" {
		t.Fatalf("grants after load = %+v, want the expired one dropped", loaded.AccessGrants)
	}
}

func TestADenialDropsThePersonsPendingOnceGrantOnly(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	expires := accessGrantsNow().Add(time.Hour)
	for _, person := range []string{"ana", "bob"} {
		if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: person, Kind: connection.GrantOnce, Level: contracts.LevelRead, Expires: expires}, accessGrantsNow()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutAccessGrant(connection.Grant{Connection: "banyan:max-1", Person: "ana", Kind: connection.GrantDenied, Expires: expires}, accessGrantsNow()); err != nil {
		t.Fatal(err)
	}
	if _, spent, err := s.TakeOnceGrant("banyan:max-1", "ana", contracts.LevelRead, accessGrantsNow()); err != nil || spent {
		t.Fatal("a denial left the once grant spendable")
	}
	if _, spent, err := s.TakeOnceGrant("banyan:max-1", "bob", contracts.LevelRead, accessGrantsNow()); err != nil || !spent {
		t.Fatal("a denial of ana dropped the once grant of bob")
	}
	if !s.AccessDenied("banyan:max-1", "ana", accessGrantsNow()) {
		t.Fatal("the denial is not in force")
	}
}
