package host

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestUnderLockRetirementsShareOneGraceInReconcile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
		names := []string{"start-a", "start-b", "start-c"}
		h := newHub(st, nil, nil, t.TempDir(), sessionListRegistry(t), nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
		h.runtime = isolatedRuntimeDir(t)
		h.teardownGrace = reconcileGrace
		release := make(chan struct{})
		defer close(release)
		h.stopBridge = func(string) error {
			<-release
			return nil
		}
		h.startBridge = func(sess state.Session, _ time.Duration) error {
			return st.SetArchived(sess.Name, true)
		}
		for _, name := range names {
			if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1", Incarnation: name}, nil); err != nil {
				t.Fatal(err)
			}
			finished := make(chan struct{})
			close(finished)
			h.live[name] = liveSession{cancel: func() {}, done: finished, release: func() {}}
		}

		started := time.Now()
		batch := h.reconcile(t.Context())
		elapsed := time.Since(started)
		batch.await(h)
		if bound := reconcileGrace + reconcileGrace/2; elapsed > bound {
			t.Fatalf("reconcile took %v retiring three sessions archived during start, want at most %v: each under-lock retirement waited its own grace", elapsed, bound)
		}
		for _, name := range names {
			if h.isLive(name) {
				t.Fatalf("session %s archived during start stayed live", name)
			}
		}
	})
}
