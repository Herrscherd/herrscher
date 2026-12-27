package host

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestSeedTokenIsRefusedForAnArchivedSession(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "doomed", ChannelID: "c-doomed", Incarnation: "doomed"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetArchived("doomed", true); err != nil {
		t.Fatal(err)
	}
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	seedCtx, endSeed := context.WithCancel(t.Context())
	t.Cleanup(endSeed)
	if token := sessionTab.tokens.Lend(seedCtx, "doomed", sessionstore.Open(store)); token != "" {
		t.Fatal("a seed lease was issued for an archived session")
	}
}
