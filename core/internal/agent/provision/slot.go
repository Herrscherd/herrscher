package provision

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type holdKey struct{}

type hold struct {
	slot chan struct{}
	held bool
}

func (h *hold) release() {
	if h.held {
		h.held = false
		<-h.slot
	}
}

func (d *Desk) enter(ctx context.Context) (context.Context, func(), error) {
	ctx, cancel := context.WithTimeout(ctx, d.needs.Budget)
	select {
	case d.slot <- struct{}{}:
		taken := &hold{slot: d.slot, held: true}
		return context.WithValue(ctx, holdKey{}, taken), func() {
			taken.release()
			cancel()
		}, nil
	case <-ctx.Done():
		cancel()
		return nil, nil, ErrBusy
	}
}

func yieldSlot(ctx context.Context, wait func()) bool {
	taken, entered := ctx.Value(holdKey{}).(*hold)
	if !entered || !taken.held {
		wait()
		return true
	}
	taken.release()
	wait()
	select {
	case taken.slot <- struct{}{}:
		taken.held = true
		return true
	case <-ctx.Done():
		return false
	}
}

func (d *Desk) withConsent(ctx context.Context, session string) context.Context {
	if d.needs.Consent == nil {
		return ctx
	}
	return agent.WithTrackedConsent(ctx, agent.TrackedGate{
		Consent: func(ctx context.Context, rel string, ask bool) bool {
			return d.needs.Consent(ctx, session, rel, ask)
		},
		Questions: &d.questions,
		Pause:     yieldSlot,
	})
}
