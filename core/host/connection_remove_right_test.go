package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRemoveRefusesAUserWithoutTheManageRight(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.store = orgTestStore(t)
	reviewJoin(t, fx.store, reviewAna, state.OrgRoleMember)
	input := connectionInput(map[string]string{connRefParam: shareTestConnection})
	err := removeConnectionWithToken(principalCtx(t, reviewAna), clitext.NewMessages(), fx.store, fx.catalog.over(fx.store), fx.tokens, input)
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight: a member without the Gérer right cannot remove a connection", err)
	}
	if owner := fx.store.ConnectionOwner(shareTestConnection); owner != state.LocalPersonID {
		t.Fatalf("owner after refused remove = %q, want %q: the connection must still be there", owner, state.LocalPersonID)
	}
}

func TestRemoveAllowsTheOwnerWhoAdministersTheConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.store = shareTestStore(t)
	addShareTestConnectionOwnedBy(t, fx.store, shareTestConnection, reviewAna)
	input := connectionInput(map[string]string{connRefParam: shareTestConnection})
	if err := removeConnectionWithToken(principalCtx(t, reviewAna), clitext.NewMessages(), fx.store, fx.catalog.over(fx.store), fx.tokens, input); err != nil {
		t.Fatalf("remove by the owner failed: %v", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the owner's remove", rows)
	}
}
