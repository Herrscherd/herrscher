//go:build unix

package host

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestGoLiveReportsACommandSocketItCannotOpen(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	name := "golive-" + newTurnID()
	if err := ensureRuntimeDir(clitext.NewMessages(), layout, SessionCommandSocketPathIn(layout, "", name)); err != nil {
		t.Fatal(err)
	}
	answeringListener(t, SessionCommandSocketPathIn(layout, "", name))
	h := newHub(
		state.NewState(filepath.Join(t.TempDir(), "state.json")),
		nil,
		nil,
		t.TempDir(),
		nil,
		nil,
		testApprovals(t),
		newSessionTable(clitext.NewMessages(), nil, nil),
		config.PluginWritesAllow,
	)
	h.runtime = layout
	err := h.goLive(t.Context(), state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: "incarnation"})
	if !errors.Is(err, errSocketTaken) {
		t.Fatalf("goLive with a taken command socket = %v, want errSocketTaken", err)
	}
	if _, live := h.live[name]; live {
		t.Fatal("a session whose command socket is taken was reported live")
	}
	if conn, dialErr := control.Dial(control.SocketPath(layout, "", name)); dialErr == nil {
		obs.LogCleanup(conn.Close())
		t.Fatal("the control socket stayed open after the session failed to start")
	}
}
