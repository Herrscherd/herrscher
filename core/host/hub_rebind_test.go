package host

import (
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func liveEntry(h *hub, name string) (liveSession, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	live, ok := h.live[name]
	return live, ok
}

func TestADormantSessionIsServedOnNoGatewayUntilItIsBoundAndThenRestartsOnItsGateways(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSession(state.Session{Name: "triage", ChannelID: "c1", Incarnation: "triage"}); err != nil {
		t.Fatal(err)
	}
	gws := []Deps{{Gateway: fakeContributor{kind: "chat"}}}
	h := newHub(st, nil, gws, t.TempDir(), sessionListRegistry(t), nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.stopLive)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	h.startReconcile(t.Context())
	dormant, live := liveEntry(h, "triage")
	if !live || len(boundGateways(gws, dormant.gateways)) != 0 {
		t.Fatalf("dormant triage live %v on %v, want it live on no gateway", live, dormant.gateways)
	}
	if err := st.SetSessionGateways("triage", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	bound, live := liveEntry(h, "triage")
	if !live || !slices.Equal(bound.gateways, []string{"chat"}) || bound.done == dormant.done {
		t.Fatalf("triage after its binding changed live %v on %v (restarted %v), want it restarted on [chat]", live, bound.gateways, bound.done != dormant.done)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	if again, _ := liveEntry(h, "triage"); again.done != bound.done {
		t.Fatal("triage restarted although its binding stayed the same")
	}
}
