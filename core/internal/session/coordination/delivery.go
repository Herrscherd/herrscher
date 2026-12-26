package coordination

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

const (
	deliveryAttempts = 50
	deliveryBackoff  = 100 * time.Millisecond
)

func (c *Coordinator) deliver(ctx context.Context, session, text string, handoff backlog.Handoff) bool {
	for range deliveryAttempts {
		if c.Inbox.SeedAttempt(session, text, handoff) {
			return true
		}
		select {
		case <-ctx.Done():
			c.Inbox.RefuseSeed(session, text, handoff)
			return false
		case <-time.After(deliveryBackoff):
		}
	}
	c.Inbox.RefuseSeed(session, text, handoff)
	return false
}

func briefFrom(lead string) backlog.Handoff {
	if lead == "" {
		return backlog.Handoff{}
	}
	return backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: lead, Genre: exchange.Brief}}
}

func messageFrom(worker string, genre exchange.Genre) backlog.Handoff {
	return backlog.Handoff{Exchange: exchange.Exchange{From: worker, Genre: genre}}
}
