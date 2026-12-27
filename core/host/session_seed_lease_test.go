package host

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestLiveSessionAllowedAdmitsOnlyActiveSessions(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"live", "doomed"} {
		if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c-" + name, Incarnation: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetArchived("doomed", true); err != nil {
		t.Fatal(err)
	}
	allowed := liveSessionAllowed(store)
	if !allowed("live") {
		t.Fatal("an active session is refused by the live predicate")
	}
	if allowed("doomed") {
		t.Fatal("an archived session is admitted by the live predicate")
	}
	if allowed("ghost") {
		t.Fatal("a session absent from the store is admitted by the live predicate")
	}
}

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
	if token := sessionTab.tokens.Lend(seedCtx, "doomed", liveSessionAllowed(store)); token != "" {
		t.Fatal("a seed lease was issued for an archived session")
	}
}
