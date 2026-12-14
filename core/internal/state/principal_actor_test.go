package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAnEmptyPrincipalActsAsNobodyNotAsTheLocalPerson(t *testing.T) {
	st := newOrgState(t)
	if person, err := st.ActorOfPrincipal(""); !errors.Is(err, ErrCallerUnlinked) {
		t.Fatalf("an empty principal resolved to %q: err = %v, want ErrCallerUnlinked", person, err)
	}
}

func TestTheLocalPrincipalStillActsAsTheLocalPerson(t *testing.T) {
	st := newOrgState(t)
	if person, err := st.ActorOfPrincipal(authz.LocalPrincipal); err != nil || person != LocalPersonID {
		t.Fatalf("the local principal resolved to %q, %v, want %q", person, err, LocalPersonID)
	}
}
