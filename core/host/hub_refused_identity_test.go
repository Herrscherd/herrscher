package host

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func journalStartUnderLock(h *hub, name string, err error) {
	h.lifecycle.Lock()
	h.journalStart(name, err)
	h.releaseLifecycle()
}

func TestARefusalDoesNotCarryOverToAReplacementSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	var warnings bytes.Buffer
	h := newHub(st, nil, nil, t.TempDir(), sessionListRegistry(t), nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(&warnings))
	startErr := errors.New("bridge refused")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "reused", ChannelID: "c1", Incarnation: "first"}, nil); err != nil {
		t.Fatal(err)
	}
	journalStartUnderLock(h, "reused", startErr)
	if _, err := st.RemoveSession("reused"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "reused", ChannelID: "c1", Incarnation: "second"}, nil); err != nil {
		t.Fatal(err)
	}
	journalStartUnderLock(h, "reused", startErr)

	if got := strings.Count(warnings.String(), "\n"); got != 2 {
		t.Fatalf("two refusals of two sessions sharing a name wrote %d warnings, want 2:\n%s", got, warnings.String())
	}
}
