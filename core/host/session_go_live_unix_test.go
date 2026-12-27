//go:build unix

package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func TestGoLiveReportsACommandSocketItCannotOpen(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	name := "golive-" + turn.NewID()
	if err := layout.Check(daemonlink.SessionCommandPath(layout, "", name)); err != nil {
		t.Fatal(err)
	}
	daemontest.Handle(t, daemonlink.SessionCommandPath(layout, "", name), hangUp)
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
	if !isTaken(err) {
		t.Fatalf("goLive with a taken command socket = %v, want the socket another daemon serves", err)
	}
	if _, live := h.live[name]; live {
		t.Fatal("a session whose command socket is taken was reported live")
	}
	if conn, dialErr := control.Dial(control.SocketPath(layout, "", name)); dialErr == nil {
		obs.LogCleanup(conn.Close())
		t.Fatal("the control socket stayed open after the session failed to start")
	}
}
