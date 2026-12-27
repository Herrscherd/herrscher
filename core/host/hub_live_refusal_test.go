package host

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestRefusedBridgeLeavesAnAlreadyLiveSessionListening(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	name := "live-refusal-" + turn.NewID()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	h.runtime = layout
	t.Cleanup(func() { h.goDead(name) })
	sess := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}
	if err := h.goLive(t.Context(), sess); err != nil {
		t.Fatal(err)
	}
	h.startBridge = func(state.Session, time.Duration) error { return supervisor.ErrStillStopping }

	_, err := h.goLiveAndPersist(t.Context(), sess, func() error { return nil })
	if !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("goLiveAndPersist = %v, want ErrStillStopping", err)
	}
	if !h.isLive(name) {
		t.Fatal("a refused bridge dropped a session that was already live")
	}
	conn, err := control.Dial(control.SocketPath(layout, "", name))
	if err != nil {
		t.Fatalf("the control socket of the live session was closed by a refused bridge: %v", err)
	}
	obs.LogCleanup(conn.Close())
}
