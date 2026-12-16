package host

import (
	"context"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type kindedGateway struct {
	fakeGateway

	kind string
}

func (g kindedGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func kindedDep(kind string) Deps {
	return Deps{Gateway: kindedGateway{kind: kind}}
}

func boundKinds(driver *sessionDriver) []string {
	var kinds []string
	for _, gw := range driver.boundGateways() {
		kinds = append(kinds, gw.Gateway.Manifest().Kind)
	}
	return kinds
}

func TestRebindFollowsTheStoreOnALiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"telegram"}}, nil); err != nil {
		t.Fatal(err)
	}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways([]Deps{kindedDep("telegram"), kindedDep("discord")}, []string{"telegram"}), nil, nil, nil)
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("telegram"), kindedDep("discord")}
	table.register("alpha", driver)

	if _, err := st.FollowSessionGateway("alpha", "discord", followLevelAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if !table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported no live session for alpha")
	}
	if got := boundKinds(driver); !slices.Equal(got, []string{"telegram", "discord"}) {
		t.Fatalf("after mirror the driver is bound to %v, want telegram and discord", got)
	}

	if _, err := st.FollowSessionGateway("alpha", "discord", followAgreement, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	if got := boundKinds(driver); !slices.Equal(got, []string{"discord"}) {
		t.Fatalf("after transfer the driver is bound to %v, want only discord", got)
	}
}

func TestRebindReportsNoLiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"telegram"}}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("telegram")}

	if table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported a live session for a session that is not running")
	}
}

type countingReader struct {
	reads atomic.Int64
}

func (r *countingReader) Enabled() bool          { return true }
func (r *countingReader) DefaultChannel() string { return "chan" }
func (r *countingReader) EnsureChannel(context.Context, string, string) (contracts.Channel, error) {
	return contracts.Channel{}, nil
}

func (r *countingReader) Read(context.Context, string, int, string) ([]contracts.Message, error) {
	r.reads.Add(1)
	return nil, nil
}

func (r *countingReader) Unreact(context.Context, string, string, string) error { return nil }

func (r *countingReader) UpsertStatusMessage(context.Context, string, string, string) (string, error) {
	return "", nil
}

func readingDep(kind string, reader *countingReader) Deps {
	return Deps{Gateway: kindedGateway{kind: kind}, Reader: reader}
}

func TestRebindStartsAndStopsThePollersOfTheBoundGateways(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"telegram"}}, nil); err != nil {
		t.Fatal(err)
	}
	telegram, discord := &countingReader{}, &countingReader{}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{readingDep("telegram", telegram), readingDep("discord", discord)}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways(table.gateways, []string{"telegram"}), nil, nil, nil)
	driver.channel = "chan"
	table.register("alpha", driver)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go driver.run(ctx)
	waitForReads(t, telegram)

	if _, err := st.FollowSessionGateway("alpha", "discord", followLevelAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	table.Rebind(st, "alpha")
	waitForReads(t, discord)

	if _, err := st.FollowSessionGateway("alpha", "discord", followLevelAll, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	stalled := telegram.reads.Load()
	time.Sleep(3 * pollInterval)
	if telegram.reads.Load() != stalled {
		t.Fatal("the poller of a gateway released by the transfer kept reading")
	}
}

func waitForReads(t *testing.T, reader *countingReader) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for reader.reads.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no poller read the gateway")
		}
		time.Sleep(time.Millisecond)
	}
}
