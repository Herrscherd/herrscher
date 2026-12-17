package state

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPutShareWhenEvaluatesTheRightUnderTheStateLock(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := Share{Connection: "banyan:max-1", Kind: ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: ShareOriginCommand, GrantedBy: LocalPersonID}
	permit := func(Right) bool {
		if s.mu.TryLock() {
			s.mu.Unlock()
			t.Error("the permit ran without the state lock: a right could change between the check and the write")
		}
		return true
	}
	if err := s.PutShareWhen(share, computed("banyan:max-1"), LocalPersonID, permit); err != nil {
		t.Fatal(err)
	}
}

func TestPutShareWhenRefusedWritesNothing(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := Share{Connection: "banyan:max-1", Kind: ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: ShareOriginCommand, GrantedBy: LocalPersonID}
	refused := func(Right) bool { return false }
	if err := s.PutShareWhen(share, computed("banyan:max-1"), "sam", refused); !errors.Is(err, ErrSharePermission) {
		t.Fatalf("err = %v, want ErrSharePermission", err)
	}
	if shares := s.SnapshotShares(); len(shares) != 0 {
		t.Fatalf("shares = %+v, want none after a refused write", shares)
	}
}

func TestPutShareWhenPassesTheRightOfTheActor(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	share := Share{Connection: "banyan:max-1", Kind: ShareToPerson, Target: "sam", Level: contracts.LevelRead, Origin: ShareOriginCommand, GrantedBy: LocalPersonID}
	var seen Right
	capture := func(right Right) bool {
		seen = right
		return true
	}
	if err := s.PutShareWhen(share, computed("banyan:max-1"), LocalPersonID, capture); err != nil {
		t.Fatal(err)
	}
	if !seen.Manages {
		t.Fatalf("right passed = %+v, want the owner's Manages right", seen)
	}
}
