package host

import (
	"context"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func tapping(d *sessionDriver) (func() []contracts.Event, context.CancelFunc) {
	var mu sync.Mutex
	var seen []contracts.Event
	d.emitTap = func(e contracts.Event) {
		mu.Lock()
		seen = append(seen, e)
		mu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	go d.pump(ctx)
	return func() []contracts.Event {
		mu.Lock()
		defer mu.Unlock()
		return append([]contracts.Event(nil), seen...)
	}, cancel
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
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		d.channel = "chan-1"
		tapped, stop := tapping(d)
		defer stop()

		if err := d.submit(context.Background(), contracts.Inbound{
			Author:       "you",
			Text:         "reprends ici",
			Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
		}, exchange{}); err != nil {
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
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		_, stop := tapping(d)
		defer stop()

		if err := d.submit(context.Background(), contracts.Inbound{
			Author:       "you",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "rec", ID: "c"},
		}, exchange{}); err != nil {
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
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "s.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "s.json"), DefaultCmd: "banyan"}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessionTab.register("s1", d)
	defer sessionTab.unregister("s1", d)

	if _, err := reg.Dispatch(WithLocalOperator(ctx), []string{"session", "send", "--name", "s1", "--text", "reprends ici", "--origin", "terminal"}); err != nil {
		t.Fatalf("session send: %v", err)
	}
	if q, ok := d.queue.take(); ok {
		if q.origin.Gateway != "terminal" {
			t.Fatalf("queued origin = %+v, want the terminal it was typed in", q.origin)
		}
	} else {
		t.Fatal("session send queued nothing")
	}

	if _, err := reg.Dispatch(ctx, []string{"session", "send", "--name", "s1", "--text", "vas-y"}); err != nil {
		t.Fatalf("session send: %v", err)
	}
	if q, ok := d.queue.take(); ok {
		if q.origin.Gateway != "" {
			t.Fatalf("queued origin = %+v, want none claimed", q.origin)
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
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		_, stop := tapping(d)
		defer stop()

		if err := d.submit(context.Background(), contracts.Inbound{Author: "script", Text: "vas-y"}, exchange{}); err != nil {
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
