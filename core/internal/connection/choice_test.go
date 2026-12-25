package connection_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestAnOrgConnectionIsProposedOnlyToItsMembers(t *testing.T) {
	fx := newFixture(t)
	ofOrg := fx.profile(t, "max-1")
	fx.orgConnection(t, ofOrg)
	if got := fx.bind(t, alice); got != ofOrg {
		t.Fatalf("member bound %q, want the organisation connection %q", got, ofOrg)
	}
	if got := fx.bind(t, bob); got != "" {
		t.Fatalf("non-member bound %q, want no connection", got)
	}
}

func TestThePersonalDefaultComesBeforeTheOrgConnection(t *testing.T) {
	fx := newFixture(t)
	personal := fx.profile(t, "max-2")
	fx.orgConnection(t, fx.profile(t, "max-1"))
	fx.attach(t, personal, alice, true)
	if got := fx.bind(t, alice); got != personal {
		t.Fatalf("bound %q, want the personal default %q before the organisation connection", got, personal)
	}
}

func TestASharedConnectionComesBeforeTheOrgConnection(t *testing.T) {
	fx := newFixture(t)
	shared := fx.profile(t, "max-3")
	fx.orgConnection(t, fx.profile(t, "max-1"))
	fx.attach(t, shared, authz.LocalPersonID, false)
	share := connection.Share{Connection: shared, Kind: connection.ShareToPerson, Target: alice, Level: contracts.LevelRead}
	if err := fx.store.PutShare(share, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if got := fx.bind(t, alice); got != shared {
		t.Fatalf("bound %q, want the shared connection %q before the organisation connection", got, shared)
	}
}

func TestOnlyAConnectionDeclaredByHandIsChosenAmongTheDeclared(t *testing.T) {
	fx := newFixture(t)
	fx.attach(t, fx.profile(t, "max-1"), alice, true)
	if got := connection.ChooseDeclared(fx.store, alice, "testbackend"); got != "" {
		t.Fatalf("chose %q, want none: an account is not declared by hand", got)
	}
}
