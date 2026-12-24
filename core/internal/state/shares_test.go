package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func TestPutShareReplacesTheShareOfTheSameTarget(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	if err := s.PutShare(share, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	share.Level = contracts.LevelSend
	if err := s.PutShare(share, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	shares := s.SnapshotShares()
	if len(shares) != 1 || shares[0].Level != contracts.LevelSend || shares[0].ID != "banyan:max-1/person:sam" {
		t.Fatalf("shares = %+v, want one share at envoyer", shares)
	}
}

func TestPutShareRefusesUnknownTargetsAndConnections(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	unknownPerson := connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "nobody", Level: contracts.LevelRead}
	if err := s.PutShare(unknownPerson, computed("banyan:max-1")); !errors.Is(err, connection.ErrShareTargetUnknown) {
		t.Fatalf("unknown person: err = %v, want ErrShareTargetUnknown", err)
	}
	unknownConnection := connection.Share{Connection: "banyan:ghost", Kind: connection.ShareToPerson, Target: authz.LocalPersonID, Level: contracts.LevelRead}
	if err := s.PutShare(unknownConnection, computed("banyan:max-1")); !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("unknown connection: err = %v, want ErrConnectionUnknown", err)
	}
	orgShare := connection.Share{Connection: "banyan:max-1", Kind: "org", Target: "vsk", Level: contracts.LevelRead}
	if err := s.PutShare(orgShare, computed("banyan:max-1")); !errors.Is(err, connection.ErrShareKindUnsupported) {
		t.Fatalf("org share: err = %v, want ErrShareKindUnsupported", err)
	}
	if got := s.SnapshotShares(); len(got) != 0 {
		t.Fatalf("refused shares were kept: %+v", got)
	}
}

func TestRemoveDeclaredConnectionDropsItsShares(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand}, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("banyan:max-1"); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotShares(); len(got) != 0 {
		t.Fatalf("shares of a removed connection survived: %+v", got)
	}
}

func TestShareOfReturnsTheShareOfThePerson(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if _, found := s.ShareOf("banyan:max-1", "sam"); found {
		t.Fatal("ShareOf found a share before one was put")
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand}, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	share, found := s.ShareOf("banyan:max-1", "sam")
	if !found || share.Level != contracts.LevelRead {
		t.Fatalf("ShareOf = %+v, %v; want the lire share", share, found)
	}
}

func TestTouchShareWritesAtMostOncePerMinute(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand}, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	if err := s.TouchShare("banyan:max-1/person:sam", start); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchShare("banyan:max-1/person:sam", start.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	share, _ := s.ShareOf("banyan:max-1", "sam")
	if share.LastUsed == nil || !share.LastUsed.Equal(start) {
		t.Fatalf("LastUsed = %v, want %v (the second touch is inside the minute)", share.LastUsed, start)
	}
	if err := s.TouchShare("banyan:max-1/person:sam", start.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	share, _ = s.ShareOf("banyan:max-1", "sam")
	if !share.LastUsed.Equal(start.Add(2 * time.Minute)) {
		t.Fatalf("LastUsed = %v, want the touch two minutes later", share.LastUsed)
	}
	if err := s.TouchShare("banyan:max-1/person:nobody", start); !errors.Is(err, connection.ErrShareUnknown) {
		t.Fatalf("unknown share: err = %v, want ErrShareUnknown", err)
	}
}

func TestSharesKeepTheirOriginAcrossALoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddPerson(organisation.Person{ID: authz.LocalPersonID, Name: authz.LocalPersonID, Identities: []string{authz.LocalPersonID}}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand}, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	shares := loaded.SnapshotShares()
	if len(shares) != 1 || shares[0].Origin != connection.ShareOriginCommand {
		t.Fatalf("shares = %+v, want one share with origin %q", shares, connection.ShareOriginCommand)
	}
}

func TestConnectionOwnerDefaultsToTheLocalPerson(t *testing.T) {
	s := newConnectionState(t)
	if got := s.ConnectionOwner("banyan:max-1"); got != authz.LocalPersonID {
		t.Fatalf("owner = %q, want %q", got, authz.LocalPersonID)
	}
}

func TestPrunedConnectionLosesItsShares(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("banyan:gone", "banyan", authz.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:gone", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead}, computed("banyan:gone", "banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotShares(); len(got) != 0 {
		t.Fatalf("shares of a vanished connection survived the prune: %+v", got)
	}
}

func TestReattachedConnectionUnderAnotherOwnerLosesItsShares(t *testing.T) {
	s := newConnectionState(t)
	for _, id := range []string{"sam", "lea"} {
		if err := s.AddPerson(organisation.Person{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AttachConnection("banyan:max-1", "banyan", authz.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.PutShare(connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand}, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("banyan:max-1", "banyan", authz.LocalPersonID, true); err != nil {
		t.Fatal(err)
	}
	if _, found := s.ShareOf("banyan:max-1", "sam"); !found {
		t.Fatal("re-attaching under the same owner dropped the share")
	}
	if err := s.AttachConnection("banyan:max-1", "banyan", "lea", false); err != nil {
		t.Fatal(err)
	}
	if _, found := s.ShareOf("banyan:max-1", "sam"); found {
		t.Fatal("a share survived a change of owner")
	}
}
