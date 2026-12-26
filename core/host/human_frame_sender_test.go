package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

func TestHumanFrameSenderPerOrigin(t *testing.T) {
	cases := []struct {
		name          string
		trigger       func(ctx context.Context, d *live.Session)
		wantWho       string
		wantDelegated bool
	}{
		{
			name: "agent delegated",
			trigger: func(_ context.Context, d *live.Session) {
				if err := d.Engine.Seed("task", backlog.Handoff{Delegated: true}); err != nil {
					panic(err)
				}
			},
			wantWho:       "handoff",
			wantDelegated: true,
		},
		{
			name: "handoff",
			trigger: func(_ context.Context, d *live.Session) {
				if err := d.Engine.Seed("task", backlog.Handoff{}); err != nil {
					panic(err)
				}
			},
			wantWho: "handoff",
		},
		{
			name: "seed",
			trigger: func(ctx context.Context, d *live.Session) {
				go func() {
					if _, err := d.Backlog.Ask(ctx, "task", newTurnID()); err != nil && ctx.Err() == nil {
						panic(err)
					}
				}()
			},
			wantWho: "seed",
		},
		{
			name: "gateway",
			trigger: func(ctx context.Context, d *live.Session) {
				if err := d.Engine.Submit(ctx, contracts.Inbound{
					Author:       "alice",
					Text:         "task",
					Conversation: contracts.Conversation{Gateway: "terminal", ID: "chan-1"},
				}, exchange.Exchange{}, nil); err != nil {
					panic(err)
				}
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
