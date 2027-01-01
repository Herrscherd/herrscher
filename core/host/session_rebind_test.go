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
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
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

func boundKinds(driver *live.Session) []string {
	var kinds []string
	for _, gw := range roomsOf(driver) {
		kinds = append(kinds, gw.Gateway.Manifest().Kind)
	}
	return kinds
}

func TestRebindFollowsTheStoreOnALiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	driver := testDriver(driverNeeds{name: "alpha", following: followedBy(boundGateways([]Deps{kindedDep("chat"), kindedDep("relay")}, []string{"chat"})...)})
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: st, gateways: []Deps{kindedDep("chat"), kindedDep("relay")}})
	table.register(driver)

	if _, err := st.FollowSessionGateway("alpha", "relay", audience.LevelAll, "", "", false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if !table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported no live session for alpha")
	}
	if got := boundKinds(driver); !slices.Equal(got, []string{"chat", "relay"}) {
		t.Fatalf("after mirror the driver is bound to %v, want chat and relay", got)
	}

	if _, err := st.FollowSessionGateway("alpha", "relay", audience.LevelAgreements, "", "", true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	if got := boundKinds(driver); !slices.Equal(got, []string{"relay"}) {
		t.Fatalf("after transfer the driver is bound to %v, want only relay", got)
	}
}

func TestRebindReportsNoLiveSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), gateways: []Deps{kindedDep("chat")}})

	if table.Rebind(st, "alpha") {
		t.Fatal("Rebind reported a live session for a session that is not running")
	}
}

const releasedPollerSilence = 150 * time.Millisecond

type countingReader struct {
	reads atomic.Int64
}

func (r *countingReader) Enabled() bool          { return true }
func (r *countingReader) DefaultChannel() string { return "chan" }
func (r *countingReader) EnsureChannel(context.Context, string, string) (gateway.Channel, error) {
	return gateway.Channel{}, nil
}

func (r *countingReader) Read(context.Context, string, int, string) ([]gateway.Message, error) {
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
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	chat, relay := &countingReader{}, &countingReader{}
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: st, gateways: []Deps{readingDep("chat", chat), readingDep("relay", relay)}})
	driver := testDriver(driverNeeds{name: "alpha", channel: "chan", following: followedBy(boundGateways(table.gateways, []string{"chat"})...)})
	table.register(driver)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go driver.Run(ctx)
	waitForReads(t, chat)

	if _, err := st.FollowSessionGateway("alpha", "relay", audience.LevelAll, "", "", false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	table.Rebind(st, "alpha")
	waitForReads(t, relay)

	if _, err := st.FollowSessionGateway("alpha", "relay", audience.LevelAll, "", "", true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	table.Rebind(st, "alpha")
	stalled := chat.reads.Load()
	time.Sleep(releasedPollerSilence)
	if chat.reads.Load() != stalled {
		t.Fatal("the poller of a gateway released by the transfer kept reading")
	}
}

func waitForReads(t *testing.T, reader *countingReader) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), "a poller reads the gateway", func() bool {
		return reader.reads.Load() > 0
	})
}

type scriptedStore struct {
	mu      sync.Mutex
	current state.Session
	reads   int
	stalled chan struct{}
	release chan struct{}
	late    chan struct{}
}

func (s *scriptedStore) set(session state.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = session
}

func (s *scriptedStore) FindSession(string) (state.Session, bool) {
	s.mu.Lock()
	s.reads++
	read := s.reads
	session := s.current
	s.mu.Unlock()
	switch read {
	case 1:
		s.stalled <- struct{}{}
		<-s.release
	case 2:
		s.late <- struct{}{}
	}
	return session, true
}

func TestRebindsAreSerializedSoTheLastStoreReadWins(t *testing.T) {
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: noticeState(t), gateways: []Deps{readingDep("chat", &countingReader{}), readingDep("relay", &countingReader{})}})
	driver := testDriver(driverNeeds{name: "alpha", channel: "chan", following: followedBy(boundGateways(table.gateways, []string{"chat"})...)})
	table.register(driver)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go driver.Run(ctx)

	store := &scriptedStore{
		current: state.Session{Name: "alpha", Gateways: []string{"chat"}},
		stalled: make(chan struct{}, 1),
		release: make(chan struct{}),
		late:    make(chan struct{}, 1),
	}
	var first, second sync.WaitGroup
	first.Add(1)
	go func() {
		defer first.Done()
		table.Rebind(store, "alpha")
	}()
	<-store.stalled

	store.set(state.Session{Name: "alpha", Gateways: []string{"relay"}})
	second.Add(1)
	go func() {
		defer second.Done()
		table.Rebind(store, "alpha")
	}()
	select {
	case <-store.late:
		second.Wait()
	case <-time.After(time.Second):
	}
	close(store.release)
	first.Wait()
	second.Wait()

	if got := boundKinds(driver); !slices.Equal(got, []string{"relay"}) {
		t.Fatalf("the driver is bound to %v, want the store's latest read [relay]: the earlier rebind bound its stale read after the later one", got)
	}
}
