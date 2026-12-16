package host

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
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
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways([]Deps{kindedDep("chat"), kindedDep("relay")}, []string{"chat"}), nil, nil, nil)
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("chat"), kindedDep("relay")}
	table.register("alpha", driver)

	if _, err := st.FollowSessionGateway("alpha", "relay", followLevelAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if !table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported no live session for alpha")
	}
	if got := boundKinds(driver); !slices.Equal(got, []string{"chat", "relay"}) {
		t.Fatalf("after mirror the driver is bound to %v, want chat and relay", got)
	}

	if _, err := st.FollowSessionGateway("alpha", "relay", followAgreement, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	if got := boundKinds(driver); !slices.Equal(got, []string{"relay"}) {
		t.Fatalf("after transfer the driver is bound to %v, want only relay", got)
	}
}

func TestRebindReportsNoLiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{kindedDep("chat")}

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
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	chat, relay := &countingReader{}, &countingReader{}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{readingDep("chat", chat), readingDep("relay", relay)}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways(table.gateways, []string{"chat"}), nil, nil, nil)
	driver.channel = "chan"
	table.register("alpha", driver)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go driver.run(ctx)
	waitForReads(t, chat)

	if _, err := st.FollowSessionGateway("alpha", "relay", followLevelAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	table.Rebind(st, "alpha")
	waitForReads(t, relay)

	if _, err := st.FollowSessionGateway("alpha", "relay", followLevelAll, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	stalled := chat.reads.Load()
	time.Sleep(3 * pollInterval)
	if chat.reads.Load() != stalled {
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

func TestConcurrentRebindsLeaveTheGatewaysOfTheStore(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(newHostMessages(), nil, nil, nil)
	table.gateways = []Deps{readingDep("chat", &countingReader{}), readingDep("relay", &countingReader{})}
	driver := newSessionDriver(newHostMessages(), nil, "alpha", boundGateways(table.gateways, []string{"chat"}), nil, nil, nil)
	driver.channel = "chan"
	table.register("alpha", driver)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go driver.run(ctx)

	var rebinders sync.WaitGroup
	var done atomic.Bool
	for range 8 {
		rebinders.Add(1)
		go func() {
			defer rebinders.Done()
			for !done.Load() {
				table.Rebind(st, "alpha")
			}
		}()
	}
	for round := range 1000 {
		if _, err := st.FollowSessionGateway("alpha", "relay", followLevelAll, round%2 == 1); err != nil {
			t.Fatalf("follow round %d: %v", round, err)
		}
		table.Rebind(st, "alpha")
	}
	done.Store(true)
	rebinders.Wait()

	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("the session vanished from the store")
	}
	want := slices.Clone(sess.BoundGateways())
	got := boundKinds(driver)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("the driver is bound to %v after concurrent rebinds, the store says %v", got, want)
	}
}
