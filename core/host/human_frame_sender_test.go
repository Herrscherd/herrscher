package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestParentSpawnedWorkersAreSeededAsDelegatedSenders(t *testing.T) {
	cases := []struct {
		name      string
		spawn     func(ctx context.Context, c *coordinator) error
		wantSeeds int
	}{
		{
			name: "delegate",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, err := c.Delegate(ctx, contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "écris"})
				return err
			},
			wantSeeds: 1,
		},
		{
			name: "delegate-role",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, err := c.Delegate(ctx, contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Role: "research", Task: "écris"})
				return err
			},
			wantSeeds: 1,
		},
		{
			name: "fanout",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, err := c.FanOut(ctx, contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"t1", "t2"}})
				return err
			},
			wantSeeds: 2,
		},
		{
			name: "fanout-role",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, err := c.FanOut(ctx, contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Role: "research", Tasks: []string{"t1", "t2"}})
				return err
			},
			wantSeeds: 2,
		},
		{
			name: "route",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, _, err := c.Route(ctx, contracts.RouteRequest{FromSession: "lead", Task: "un module lua"})
				return err
			},
			wantSeeds: 1,
		},
		{
			name: "route-role",
			spawn: func(ctx context.Context, c *coordinator) error {
				_, _, err := c.Route(ctx, contracts.RouteRequest{FromSession: "lead", Role: "research", Task: "un module lua"})
				return err
			},
			wantSeeds: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var senders []backlog.Handoff
			seed := func(_, _ string, sender backlog.Handoff) bool { senders = append(senders, sender); return true }
			sessions := fakeSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: backendfixture.Kind}}}
			scripter := agent.Agent{Name: "scripter", Tags: []string{"lua"}, WorkerModels: map[string]string{"research": "gum-mini"}}
			agents := fakeAgents{
				known:    map[string]bool{"scripter": true},
				profiles: map[string]agent.Agent{"scripter": scripter},
				roster:   []agent.Agent{scripter},
			}
			c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, agents, &fakeWTC{clean: true}, sessions, &fakeCloser{}, seed)

			if err := tc.spawn(context.Background(), c); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			want := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
			if len(senders) != tc.wantSeeds {
				t.Fatalf("%s seeded %d workers, want %d", tc.name, len(senders), tc.wantSeeds)
			}
			for _, got := range senders {
				if got != want {
					t.Fatalf("%s sender = %+v, want %+v", tc.name, got, want)
				}
			}
		})
	}
}

func TestHandoffIsSeededWithoutDelegatedSender(t *testing.T) {
	cr := &fakeCreator{}
	var senders []backlog.Handoff
	seed := func(_, _ string, sender backlog.Handoff) bool { senders = append(senders, sender); return true }
	sessions := fakeSessions{list: []state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha", Vendor: backendfixture.Kind}}}
	c := newCoordinator(clitext.NewMessages(), cr, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWTC{clean: true}, sessions, &fakeCloser{}, seed)

	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{FromSession: "alpha", ToAgent: "scripter", Task: "finir"}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if len(senders) != 1 || senders[0] != (backlog.Handoff{}) {
		t.Fatalf("handoff sender = %+v, want the zero sender", senders)
	}
}

func TestHumanFrameSenderPerOrigin(t *testing.T) {
	cases := []struct {
		name          string
		trigger       func(ctx context.Context, d *live.Session)
		wantWho       string
		wantDelegated bool
	}{
		{
			name:          "agent delegated",
			trigger:       seedingWith(backlog.Handoff{Delegated: true}),
			wantWho:       "handoff",
			wantDelegated: true,
		},
		{
			name:    "handoff",
			trigger: seedingWith(backlog.Handoff{}),
			wantWho: "handoff",
		},
		{
			name:    "seed",
			trigger: askingInBackground,
			wantWho: "seed",
		},
		{
			name:    "gateway",
			trigger: submittingAsAlice,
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
			go d.Engine.Run(ctx)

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

func seedingWith(handoff backlog.Handoff) func(context.Context, *live.Session) {
	return func(_ context.Context, d *live.Session) {
		if err := d.Engine.Seed("task", handoff); err != nil {
			panic(err)
		}
	}
}

func askingInBackground(ctx context.Context, d *live.Session) {
	go func() {
		if _, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "task", TurnID: newTurnID()}); err != nil && ctx.Err() == nil {
			panic(err)
		}
	}()
}

func submittingAsAlice(ctx context.Context, d *live.Session) {
	if err := d.Engine.Submit(ctx, contracts.Inbound{
		Author:       "alice",
		Text:         "task",
		Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
	}, exchange.Exchange{}, nil); err != nil {
		panic(err)
	}
}
