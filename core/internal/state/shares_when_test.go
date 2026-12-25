package state

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func TestPutShareWhenEvaluatesTheRightUnderTheStateLock(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	permit := func(connection.Right) bool {
		if s.mu.TryLock() {
			s.mu.Unlock()
			t.Error("the permit ran without the state lock: a right could change between the check and the write")
		}
		return true
	}
	if err := s.PutShareWhen(share, computed("banyan:max-1"), authz.LocalPersonID, permit); err != nil {
		t.Fatal(err)
	}
}

func TestPutShareWhenRefusedWritesNothing(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	refused := func(connection.Right) bool { return false }
	if err := s.PutShareWhen(share, computed("banyan:max-1"), "sam", refused); !errors.Is(err, connection.ErrSharePermission) {
		t.Fatalf("err = %v, want ErrSharePermission", err)
	}
	if shares := s.SnapshotShares(); len(shares) != 0 {
		t.Fatalf("shares = %+v, want none after a refused write", shares)
	}
}

func TestPutShareWhenPassesTheRightOfTheActor(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := connection.Share{Connection: "banyan:max-1", Kind: connection.ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: connection.ShareOriginCommand, GrantedBy: authz.LocalPersonID}
	var seen connection.Right
	capture := func(right connection.Right) bool {
		seen = right
		return true
	}
	if err := s.PutShareWhen(share, computed("banyan:max-1"), authz.LocalPersonID, capture); err != nil {
		t.Fatal(err)
	}
	if !seen.Manages {
		t.Fatalf("right passed = %+v, want the owner's Manages right", seen)
	}
}
