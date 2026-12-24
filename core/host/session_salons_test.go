package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeSalons struct {
	opened     []string
	discarded  []string
	checked    []string
	err        error
	checkErr   error
	discardErr error
	beforeOpen func()

	beforeDiscard func()
}

func followLanguage() i18n.Language { return i18n.English }

var errSaveRefused = errors.New("save refused")

func (f *fakeSalons) CheckGatewaySalon(_ context.Context, _, channelID string) error {
	f.checked = append(f.checked, channelID)
	return f.checkErr
}

func (f *fakeSalons) OpenGatewaySalon(_ context.Context, kind, _, _ string) (string, error) {
	if f.beforeOpen != nil {
		f.beforeOpen()
	}
	if f.err != nil {
		return "", f.err
	}
	id := kind + "-salon-" + strconv.Itoa(len(f.opened)+1)
	f.opened = append(f.opened, id)
	return id, nil
}

func (f *fakeSalons) DiscardGatewaySalon(_ context.Context, _, channelID string) error {
	if f.beforeDiscard != nil {
		f.beforeDiscard()
	}
	f.discarded = append(f.discarded, channelID)
	return f.discardErr
}

type countingGateway struct {
	kindedGateway

	emitted *int
}

func (g countingGateway) Emit(contracts.Event) {
	*g.emitted++
}

func sessionOf(t *testing.T, st *state.State) state.Session {
	t.Helper()
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session alpha vanished")
	}
	return sess
}

func salonsOf(t *testing.T, table *sessionTable) *fakeSalons {
	t.Helper()
	salons, ok := table.salons.(*fakeSalons)
	if !ok {
		t.Fatalf("table salons are %T, want *fakeSalons", table.salons)
	}
	return salons
}

func TestFollowOpensOneSalonPerNewGateway(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	for range 2 {
		if _, err := cmd.Run(context.Background(), followArgs(nil)); err != nil {
			t.Fatal(err)
		}
	}
	salons := salonsOf(t, table)
	if len(salons.opened) != 1 {
		t.Fatalf("salons opened = %v, want one for the gateway followed twice", salons.opened)
	}
	if got := sessionOf(t, st).Salons[followProbeKind]; got != salons.opened[0] {
		t.Fatalf("the session binds salon %q, want the one opened %q", got, salons.opened[0])
	}
}

func TestFollowBindsNothingWhenNoSalonCanBeOpened(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	table.salons = &fakeSalons{err: errors.New("no channel")}
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err == nil {
		t.Fatal("follow whose salon cannot be opened succeeded")
	}
	if got := sessionOf(t, st).Gateways; len(got) != 0 {
		t.Fatalf("a failed salon left gateways %v bound", got)
	}
}

func TestFollowRefusesWithoutAnySalonOpener(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	table.salons = nil
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); !errors.Is(err, errFollowSalon) {
		t.Fatalf("follow without a salon opener = %v, want %v", err, errFollowSalon)
	}
}

func TestUnfollowDropsTheSalonOfTheReleasedGateway(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	if got := sessionOf(t, st).Salons; len(got) != 0 {
		t.Fatalf("salons after unfollow = %v, want none", got)
	}
}

func TestTransferFailureKeepsTheGatewaysAndArchivesTheNewSalon(t *testing.T) {
	dir := t.TempDir()
	var refuseSaves atomic.Bool
	write := func(name string, data []byte, perm os.FileMode) error {
		if refuseSaves.Load() {
			return errSaveRefused
		}
		return os.WriteFile(name, data, perm)
	}
	st := state.NewStateWith(filepath.Join(dir, "state.json"), write)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followProbeKind, Category: contracts.CategoryGateway}})
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.gateways = []Deps{{Gateway: kindedGateway{kind: followProbeKind}}, kindedDep("chat")}
	table.salons = &fakeSalons{}

	refuseSaves.Store(true)
	args := followArgs(map[string]string{paramFollowMode: followTransfer})
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), args); !errors.Is(err, errSaveRefused) {
		t.Fatalf("a refused save returned %v, want the save failure", err)
	}
	salons := salonsOf(t, table)
	if len(salons.discarded) != 1 || salons.discarded[0] != salons.opened[0] {
		t.Fatalf("salons discarded = %v, want the one opened %v", salons.discarded, salons.opened)
	}
	if got := sessionOf(t, st).Gateways; len(got) != 1 || got[0] != "chat" {
		t.Fatalf("a failed transfer left gateways %v, want the initial chat", got)
	}
}

func TestRenderChannelUsesTheSalonOfTheGateway(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	gateway := contracts.GatewaySet{Gateway: kindedGateway{kind: followProbeKind}}
	driver.bind([]contracts.GatewaySet{gateway}, nil, map[string]string{followProbeKind: "S1"})
	if got := driver.renderChannel(gateway); got != "S1" {
		t.Fatalf("the channel of a gateway with a salon is %q, want S1", got)
	}
}

func TestEmitStopsAtAGatewayReleasedByUnfollow(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	emitted := 0
	gateway := contracts.GatewaySet{Gateway: countingGateway{kindedGateway: kindedGateway{kind: followProbeKind}, emitted: &emitted}}
	event := contracts.Event{T: "text"}

	driver.bind([]contracts.GatewaySet{gateway}, nil, nil)
	driver.emitToGateway(context.Background(), 0, gateway, event)
	if emitted != 1 {
		t.Fatalf("a bound gateway received %d events, want 1", emitted)
	}

	driver.bind(nil, nil, nil)
	driver.emitToGateway(context.Background(), 0, gateway, event)
	if emitted != 1 {
		t.Fatalf("a released gateway received an event, total %d", emitted)
	}

	driver.bind([]contracts.GatewaySet{gateway}, nil, nil)
	driver.emitToGateway(context.Background(), 0, gateway, event)
	if emitted != 2 {
		t.Fatalf("a gateway followed again received %d events in total, want 2", emitted)
	}
}

type stubChannelReader struct {
	contracts.ChannelReader
}

func (*stubChannelReader) DefaultChannel() string { return "HOME" }

func TestUnfollowStopsThePollerOfTheReleasedGateway(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	cancelled := 0
	driver.bindMu.Lock()
	driver.startPoll = func(pollKey, string) context.CancelFunc {
		return func() { cancelled++ }
	}
	driver.bindMu.Unlock()
	gateway := contracts.GatewaySet{Gateway: kindedGateway{kind: followProbeKind}, Reader: &stubChannelReader{}}

	driver.bind([]contracts.GatewaySet{gateway}, nil, nil)
	if len(driver.pollers) != 1 || cancelled != 0 {
		t.Fatalf("a followed gateway has %d pollers and %d cancels, want 1 and 0", len(driver.pollers), cancelled)
	}
	driver.bind(nil, nil, nil)
	if cancelled != 1 || len(driver.pollers) != 0 {
		t.Fatalf("after unfollow: %d cancels and %d pollers left, want 1 and 0", cancelled, len(driver.pollers))
	}
}

type notifyCountingGateway struct {
	kindedGateway

	notified *int
}

func (g notifyCountingGateway) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	*g.notified++
	return "", nil
}

func TestAnInFlightNoticeIsNotSentToAReleasedGateway(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil)
	notified := 0
	gateway := notifyCountingGateway{kindedGateway: kindedGateway{kind: followProbeKind}, notified: &notified}
	driver.bind([]contracts.GatewaySet{{Gateway: gateway}}, nil, nil)
	driver.bind(nil, nil, nil)

	driver.deliverNotice(context.Background(), noticeDelivery{
		sink:   gateway,
		conv:   contracts.Conversation{Gateway: followProbeKind, ID: "S"},
		lang:   func() i18n.Language { return i18n.English },
		notice: contracts.Notice{Code: 1},
	})
	if notified != 0 {
		t.Fatalf("a notice in flight reached a released gateway %d times, want 0", notified)
	}
}
