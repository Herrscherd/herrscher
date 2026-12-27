package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

func setMemberRoleTest(t *testing.T, store *state.State, person string) {
	t.Helper()
	if _, err := store.SetRole(person, authz.RoleMember.String(), ""); err != nil {
		t.Fatal(err)
	}
}

func moveToTheOrganisation(ctx context.Context, t *testing.T, store *state.State, leases *relay.Hub, connID string) error {
	t.Helper()
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), leases, nil)
	return runConnection(ctx, reg, "move", map[string]string{"to": organisation.Owner(orgTestName)}, connID)
}

func TestAnOrgAdminWithTheMemberRoleMovesAndSharesItsConnections(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleAdmin)
	setMemberRoleTest(t, store, reviewAna)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	ctx := principalCtx(t, reviewAna)
	if role, err := accessview.Of(store).Holder(authz.PrincipalFrom(ctx)); err != nil || role != authz.Human(authz.RoleMember) {
		t.Fatalf("role = %q, want member", role)
	}
	if err := moveToTheOrganisation(ctx, t, store, &relay.Hub{}, shareTestOwnedByAna); err != nil {
		t.Fatalf("move into the administered organisation: %v", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != organisation.Owner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, nil)
	access := map[string]string{"access": contracts.LevelRead.String()}
	if err := runConnection(ctx, reg, "share", access, shareTestOwnedByAna, reviewAna); err != nil {
		t.Fatalf("share of the organisation's connection: %v", err)
	}
	if _, found := store.ShareOf(shareTestOwnedByAna, reviewAna); !found {
		t.Fatal("share not recorded for the administrator")
	}
}

func TestAPlainMemberOfTheOrganisationCannotMoveOrShareItsConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, organisation.RoleMember)
	setMemberRoleTest(t, store, reviewAna)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	if err := moveToTheOrganisation(principalCtx(t, authz.LocalPrincipal), t, store, &relay.Hub{}, shareTestOwnedByAna); err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx(t, reviewAna)
	if err := moveToTheOrganisation(ctx, t, store, &relay.Hub{}, shareTestOwnedByAna); !errors.Is(err, connection.ErrMoveRight) {
		t.Fatalf("move err = %v, want connection.ErrMoveRight", err)
	}
	reg := connectionTestRegistry(t, store, connectionTestCatalog(t), &relay.Hub{}, nil)
	access := map[string]string{"access": contracts.LevelRead.String()}
	if err := runConnection(ctx, reg, "share", access, shareTestOwnedByAna, reviewAna); !errors.Is(err, connection.ErrRight) {
		t.Fatalf("share err = %v, want connection.ErrRight", err)
	}
	if _, found := store.ShareOf(shareTestOwnedByAna, reviewAna); found {
		t.Fatal("a share was recorded for a plain member")
	}
}
