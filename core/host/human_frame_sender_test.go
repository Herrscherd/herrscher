package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestDelegatedWorkerIsSeededAsDelegatedSender(t *testing.T) {
	cr := &fakeCreator{}
	var senders []handoffSender
	seed := func(_, _ string, sender handoffSender) bool { senders = append(senders, sender); return true }
	sessions := fakeSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: backendfixture.Kind}}}
	c := newCoordinator(newHostMessages(), cr, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWTC{clean: true}, sessions, &fakeCloser{}, seed)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "écris"}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if want := (handoffSender{delegated: true}); len(senders) != 1 || senders[0] != want {
		t.Fatalf("delegate sender = %+v, want %+v", senders, want)
	}
}

func TestHandoffIsSeededWithoutDelegatedSender(t *testing.T) {
	cr := &fakeCreator{}
	var senders []handoffSender
	seed := func(_, _ string, sender handoffSender) bool { senders = append(senders, sender); return true }
	sessions := fakeSessions{list: []state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha", Vendor: backendfixture.Kind}}}
	c := newCoordinator(newHostMessages(), cr, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWTC{clean: true}, sessions, &fakeCloser{}, seed)

	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{FromSession: "alpha", ToAgent: "scripter", Task: "finir"}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if len(senders) != 1 || senders[0] != (handoffSender{}) {
		t.Fatalf("handoff sender = %+v, want the zero sender", senders)
	}
}

func TestHumanFrameSenderPerOrigin(t *testing.T) {
	cases := []struct {
		name          string
		trigger       func(ctx context.Context, d *sessionDriver)
		wantWho       string
		wantDelegated bool
	}{
		{
			name: "agent delegated",
			trigger: func(_ context.Context, d *sessionDriver) {
				d.SeedFrom("task", handoffSender{delegated: true})
			},
			wantWho:       authorHandoff,
			wantDelegated: true,
		},
		{
			name:    "handoff",
			trigger: func(_ context.Context, d *sessionDriver) { d.SeedFrom("task", handoffSender{}) },
			wantWho: authorHandoff,
		},
		{
			name: "seed",
			trigger: func(ctx context.Context, d *sessionDriver) {
				go d.SeedAndWait(ctx, "task")
			},
			wantWho: authorSeed,
		},
		{
			name: "gateway",
			trigger: func(ctx context.Context, d *sessionDriver) {
				d.submit(ctx, contracts.Inbound{
					Author:       "alice",
					Text:         "task",
					Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
				})
			},
			wantWho: "alice",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toBridge := make(chan contracts.Event, 1)
			fromBridge := make(chan contracts.Event, 1)
			d, emitted := identifiedTestDriver(toBridge, fromBridge)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go d.pump(ctx)

			tc.trigger(ctx, d)
			human := receiveTurnEvent(t, emitted)
			if human.T != eventwire.EventHuman || human.Who != tc.wantWho {
				t.Fatalf("human frame = (%s, who %q), want human from %q", human.T, human.Who, tc.wantWho)
			}
			if human.Delegated != tc.wantDelegated {
				t.Fatalf("human delegated = %v, want %v", human.Delegated, tc.wantDelegated)
			}
		})
	}
}
