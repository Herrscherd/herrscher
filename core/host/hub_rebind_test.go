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

func liveTriage(h *hub) (liveSession, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	live, ok := h.live["triage"]
	return live, ok
}

func rebindHub(t *testing.T, triage state.Session, kinds ...string) (*hub, *state.State, []Deps, *stubForgetCoord) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSession(triage); err != nil {
		t.Fatal(err)
	}
	gws := make([]Deps, 0, len(kinds))
	for _, kind := range kinds {
		gws = append(gws, Deps{Gateway: fakeContributor{kind: kind}})
	}
	coord := &stubForgetCoord{}
	h := newHub(st, nil, gws, t.TempDir(), sessionListRegistry(t), nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	h.runtime = isolatedRuntimeDir(t)
	h.coordinator = coord
	t.Cleanup(h.stopLive)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	h.startReconcile(t.Context())
	return h, st, gws, coord
}

func TestADormantSessionIsServedOnNoGatewayUntilItIsBoundAndThenRestartsOnItsGateways(t *testing.T) {
	h, st, gws, _ := rebindHub(t, state.Session{Name: "triage", ChannelID: "c1", Incarnation: "triage"}, "chat")
	dormant, live := liveTriage(h)
	if !live || len(boundGateways(gws, dormant.gateways)) != 0 {
		t.Fatalf("dormant triage live %v on %v, want it live on no gateway", live, dormant.gateways)
	}
	if err := st.SetSessionGateways("triage", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	bound, live := liveTriage(h)
	if !live || !slices.Equal(bound.gateways, []string{"chat"}) || bound.done == dormant.done {
		t.Fatalf("triage after its binding changed live %v on %v (restarted %v), want it restarted on [chat]", live, bound.gateways, bound.done != dormant.done)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	if again, _ := liveTriage(h); again.done != bound.done {
		t.Fatal("triage restarted although its binding stayed the same")
	}
}

func TestReorderingABindingDoesNotRestartTheSession(t *testing.T) {
	h, st, _, _ := rebindHub(t, state.Session{Name: "triage", ChannelID: "c1", Incarnation: "triage", Gateways: []string{"chat", "forum"}}, "chat", "forum")
	before, live := liveTriage(h)
	if !live {
		t.Fatal("triage is not live")
	}
	if err := st.SetSessionGateways("triage", []string{"forum", "chat"}); err != nil {
		t.Fatal(err)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	if after, _ := liveTriage(h); after.done != before.done {
		t.Fatal("triage restarted on a reordered binding naming the same gateways, which kills a running turn for nothing")
	}
}

func TestARebindRestartKeepsTheCoordinatorFanInCounts(t *testing.T) {
	h, st, _, coord := rebindHub(t, state.Session{Name: "triage", ChannelID: "c1", Incarnation: "triage", Gateways: []string{"chat"}}, "chat", "forum")
	before, _ := liveTriage(h)
	if err := st.SetSessionGateways("triage", []string{"forum"}); err != nil {
		t.Fatal(err)
	}
	h.reconcileUnderDispatch(t.Context()).await(h)
	after, live := liveTriage(h)
	if !live || after.done == before.done {
		t.Fatalf("triage after a rebind live %v (restarted %v), want it restarted", live, after.done != before.done)
	}
	if len(coord.forgotten) != 0 {
		t.Fatalf("a rebind restart forgot %v in the coordinator, wiping the expected and reported fan-in counts of a session that is not gone", coord.forgotten)
	}
}
