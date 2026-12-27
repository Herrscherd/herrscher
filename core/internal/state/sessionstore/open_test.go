package sessionstore

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestOnlyAnActiveSessionIsOpen(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"live", "doomed"} {
		if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c-" + name, Incarnation: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetArchived("doomed", true); err != nil {
		t.Fatal(err)
	}
	open := Open(store)
	if !open("live") {
		t.Fatal("an active session is not open")
	}
	if open("doomed") {
		t.Fatal("an archived session is open")
	}
	if open("ghost") {
		t.Fatal("a session absent from the store is open")
	}
}
