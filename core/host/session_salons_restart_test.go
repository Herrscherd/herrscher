package host

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBroughtBackListensInTheSalonOfItsGateway(t *testing.T) {
	const salon = "S1"
	name := "salon-restart-" + turn.NewID()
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
	reader := newCursorReader(1)
	gateways := []Deps{{Gateway: kindedGateway{kind: followProbeKind}, Reader: reader}}
	h := newHub(store, nil, gateways, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(func() { h.goDead(name) })

	if err := h.goLive(t.Context(), sess); err != nil {
		t.Fatal(err)
	}
	awaitStopped(t, reader)

	if got := reader.readCalls()[0].channel; got != salon {
		t.Fatalf("a session brought back reads channel %q, want %q the salon it was followed in", got, salon)
	}
	driver := h.sessions.Lookup(name)
	room, _ := driver.Audience.First()
	if got := driver.Audience.Conversation(room); got != (contracts.Conversation{Gateway: followProbeKind, ID: salon}) {
		t.Fatalf("a session brought back answers in %+v, want the salon it was followed in", got)
	}
}
