package host

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func startTapped(needs driverNeeds) (*live.Session, func() []contracts.Event, context.CancelFunc) {
	tap := &socketTap{}
	needs.publish = tap.record
	driver := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	go driver.Engine.Run(ctx)
	return driver, tap.snapshot, cancel
}

func sawReply(events []contracts.Event, text string) bool {
	for idx := range events {
		e := events[idx]
		if e.T == eventwire.EventReply && e.Done && e.Text == text {
			return true
		}
	}
	return false
}

func TestTurnSaidOutsideTheBoundChannelsIsNotPostedThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, tapped, stop := startTapped(driverNeeds{
			name:      "s1",
			channel:   "chan-1",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
			link:      bridgelink.New(toBridge, fromBridge),
		})
		defer stop()

		if err := d.Engine.Submit(context.Background(), contracts.Inbound{
			Author:       "you",
			Text:         "reprends ici",
			Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
		}, exchange.Exchange{}, nil); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if in.T != eventwire.EventInput || in.Text != "reprends ici" {
				t.Fatalf("driver wrote %+v, want the pushed input", in)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}

		requireSettled(t, func() bool { return sawReply(tapped(), "done") }, "the pushing client sees the reply on the event stream")
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.posted) != 0 || a.upserts != 0 {
			t.Fatalf("the session's channel must stay silent, got posted=%v statuses=%v", a.posted, a.statuses)
		}
	})
}

func TestTurnSaidInABoundChannelIsPostedThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, _, stop := startTapped(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		defer stop()

		if err := d.Engine.Submit(context.Background(), contracts.Inbound{
			Author:       "you",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "rec", ID: "c"},
		}, exchange.Exchange{}, nil); err != nil {
			t.Fatalf("submit: %v", err)
		}
		<-toBridge
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}

		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.posted) == 1 && a.posted[0] == "done"
		}, "a turn said in the bound channel is answered there")
	})
}

func TestSessionSendCarriesTheOriginItWasTypedIn(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "s.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "s.json"), DefaultCmd: "banyan"}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	d := testDriver(driverNeeds{name: "s1"})
	sessionTab.register(d)
	defer sessionTab.unregister(d)

	if _, err := reg.Dispatch(WithLocalOperator(ctx), []string{"session", "send", "--name", "s1", "--text", "reprends ici", "--origin", "terminal"}); err != nil {
		t.Fatalf("session send: %v", err)
	}
	if q, ok := d.Backlog.Next(); ok {
		if q.Origin.Gateway != "terminal" {
			t.Fatalf("queued origin = %+v, want the terminal it was typed in", q.Origin)
		}
	} else {
		t.Fatal("session send queued nothing")
	}

	if _, err := reg.Dispatch(ctx, []string{"session", "send", "--name", "s1", "--text", "vas-y"}); err != nil {
		t.Fatalf("session send: %v", err)
	}
	if q, ok := d.Backlog.Next(); ok {
		if q.Origin.Gateway != "" {
			t.Fatalf("queued origin = %+v, want none claimed", q.Origin)
		}
	} else {
		t.Fatal("session send queued nothing")
	}
}

func TestTurnWithNoOriginIsPostedToTheBoundChannels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, _, stop := startTapped(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		defer stop()

		if err := d.Engine.Submit(context.Background(), contracts.Inbound{Author: "script", Text: "vas-y"}, exchange.Exchange{}, nil); err != nil {
			t.Fatalf("submit: %v", err)
		}
		<-toBridge
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}

		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.posted) == 1 && a.posted[0] == "done"
		}, "a turn with no origin is answered in the session's channel")
	})
}
