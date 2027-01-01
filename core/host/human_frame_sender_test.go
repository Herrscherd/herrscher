package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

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
			if human.Body.Type() != contracts.EventHuman || eventview.Of(human).Who != tc.wantWho {
				t.Fatalf("human frame = (%s, who %q), want human from %q", human.Body.Type(), eventview.Of(human).Who, tc.wantWho)
			}
			if eventview.Of(human).Delegated != tc.wantDelegated {
				t.Fatalf("human delegated = %v, want %v", eventview.Of(human).Delegated, tc.wantDelegated)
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
		if _, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "task", TurnID: turn.NewID()}); err != nil && ctx.Err() == nil {
			panic(err)
		}
	}()
}

func submittingAsAlice(ctx context.Context, d *live.Session) {
	if err := d.Engine.Submit(ctx, gateway.Inbound{
		Author:       "alice",
		Text:         "task",
		Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
	}, exchange.Exchange{}, nil); err != nil {
		panic(err)
	}
}
