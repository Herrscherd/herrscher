package host

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBroughtBackListensInTheSalonOfItsGateway(t *testing.T) {
	const salon = "S1"
	name := "salon-restart-" + newTurnID()
	sess := state.Session{
		Person:      authz.LocalPersonID,
		Name:        name,
		Incarnation: "incarnation",
		Gateways:    []string{followProbeKind},
		Salons:      map[string]string{followProbeKind: salon},
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	reader := &salonReader{home: "HOME"}
	gateways := []Deps{{Gateway: kindedGateway{kind: followProbeKind}, Reader: reader}}
	h := newHub(store, nil, gateways, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(func() { h.goDead(name) })

	if err := h.goLive(t.Context(), sess); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the session reads its gateway", func() bool { return len(reader.readChannels()) > 0 })

	if got := reader.readChannels()[0]; got != salon {
		t.Fatalf("a session brought back reads channel %q, want %q the salon it was followed in", got, salon)
	}
	driver := h.sessions.lookup(name)
	room, _ := driver.audience.First()
	if got := driver.audience.Conversation(room); got != (contracts.Conversation{Gateway: followProbeKind, ID: salon}) {
		t.Fatalf("a session brought back answers in %+v, want the salon it was followed in", got)
	}
}
