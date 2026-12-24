package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAMemberWithoutTheManageRightRecordsNoShare(t *testing.T) {
	store := orgTestStore(t)
	reviewJoin(t, store, reviewAna, state.OrgRoleMember)
	catalog := connectionTestCatalog(t, "")
	input := contracts.Input{Rest: []string{shareTestConnection, reviewAna}, Args: map[string]string{connAccessParam: contracts.LevelRead.String()}}
	_, err := shareConnection(principalCtx(t, reviewAna), clitext.NewMessages(), clitext.NewMessages(), i18n.English, store, catalog, &relayHub{}, input)
	if !errors.Is(err, errConnectionRight) {
		t.Fatalf("err = %v, want errConnectionRight", err)
	}
	requireAccessRefusedNotice(t, err)
	if _, found := store.ShareOf(shareTestConnection, reviewAna); found {
		t.Fatal("a share was recorded for a member without the Gérer right")
	}
}
