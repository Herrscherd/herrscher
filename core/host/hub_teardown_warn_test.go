package host

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestAStuckTeardownWarnsOnceForItsWindow(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "slow", ChannelID: "c1", Incarnation: "slow"}, nil); err != nil {
		t.Fatal(err)
	}
	var warnings warntest.Buffer
	h := newHub(st, nil, nil, t.TempDir(), sessionListRegistry(t), nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(&warnings))
	h.runtime = isolatedRuntimeDir(t)
	h.teardownGrace = 30 * time.Millisecond
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	h.stopBridge = func(string) error {
		<-release
		return nil
	}
	h.live["slow"] = liveSession{
		cancel:  func() {},
		done:    make(chan struct{}),
		release: func() {},
	}

	h.goDead("slow")
	awaitSinkQuiet(t, h.sink)

	if got := strings.Count(warnings.String(), "\n"); got != 1 {
		t.Fatalf("a stuck teardown wrote %d overrun warnings, want 1:\n%s", got, warnings.String())
	}
}
