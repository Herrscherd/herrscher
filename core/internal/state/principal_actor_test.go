package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAnEmptyPrincipalActsAsNobodyNotAsTheLocalPerson(t *testing.T) {
	st := newOrgState(t)
	if actor, err := st.ActorOfPrincipal(""); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an empty principal resolved to %+v: err = %v, want ErrCallerUnlinked", actor, err)
	}
}

func TestTheLocalPrincipalStillActsAsTheLocalPerson(t *testing.T) {
	st := newOrgState(t)
	if actor, err := st.ActorOfPrincipal(authz.LocalPrincipal); err != nil || actor.Person != authz.LocalPersonID {
		t.Fatalf("the local principal resolved to %+v, %v, want person %q", actor, err, authz.LocalPersonID)
	}
}
