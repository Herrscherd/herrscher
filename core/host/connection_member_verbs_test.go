package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func setMemberRoleTest(t *testing.T, store *state.State, person string) {
	t.Helper()
	if _, err := store.SetRole(person, authz.RoleMember.String(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestAnOrgAdminWithTheMemberRoleMovesAndSharesItsConnections(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleAdmin)
	setMemberRoleTest(t, store, reviewAna)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	ctx := principalCtx(t, reviewAna)
	if role, err := heldBy(authz.PrincipalFrom(ctx), store); err != nil || role != authz.Human(authz.RoleMember) {
		t.Fatalf("role = %q, want member", role)
	}
	if _, err := moveConnection(ctx, clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestOwnedByAna)); err != nil {
		t.Fatalf("move into the administered organisation: %v", err)
	}
	if owner := store.ConnectionOwner(shareTestOwnedByAna); owner != state.OrgOwner(orgTestName) {
		t.Fatalf("owner = %q, want the organisation", owner)
	}
	input := contracts.Input{Rest: []string{shareTestOwnedByAna, reviewAna}, Args: map[string]string{connAccessParam: contracts.LevelRead.String()}}
	if _, err := shareConnection(ctx, clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, connectionTestCatalog(t, ""), &relayHub{}, input); err != nil {
		t.Fatalf("share of the organisation's connection: %v", err)
	}
	if _, found := store.ShareOf(shareTestOwnedByAna, reviewAna); !found {
		t.Fatal("share not recorded for the administrator")
	}
}

func TestAPlainMemberOfTheOrganisationCannotMoveOrShareItsConnection(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	setMemberRoleTest(t, store, reviewAna)
	addShareTestConnectionOwnedBy(t, store, shareTestOwnedByAna, reviewAna)
	if _, err := moveConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestOwnedByAna)); err != nil {
		t.Fatal(err)
	}
	ctx := principalCtx(t, reviewAna)
	if _, err := moveConnection(ctx, clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, &relayHub{}, reviewMoveInput(shareTestOwnedByAna)); !errors.Is(err, errConnectionMoveRight) {
		t.Fatalf("move err = %v, want errConnectionMoveRight", err)
	}
	input := contracts.Input{Rest: []string{shareTestOwnedByAna, reviewAna}, Args: map[string]string{connAccessParam: contracts.LevelRead.String()}}
	if _, err := shareConnection(ctx, clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, connectionTestCatalog(t, ""), &relayHub{}, input); !errors.Is(err, errConnectionRight) {
		t.Fatalf("share err = %v, want errConnectionRight", err)
	}
	if _, found := store.ShareOf(shareTestOwnedByAna, reviewAna); found {
		t.Fatal("a share was recorded for a plain member")
	}
}
