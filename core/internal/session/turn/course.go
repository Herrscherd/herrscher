package turn

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type course struct {
	*Engine

	event    contracts.Event
	recorded *record.Turn
	ceiling  ceiling
	files    outbox.Frame
}

func (c *course) run(ctx context.Context) {
	c.recorded.Begin()
	c.needs.Link.ForgetHangUp()
	if c.send(ctx) && c.await(ctx) {
		return
	}
	c.recorded.Abandon(ctx)
	if c.event.T == eventwire.EventInput {
		c.needs.Voice.Show(ctx, contracts.Event{T: eventwire.EventAbandoned})
	}
}

func (c *course) send(ctx context.Context) bool {
	announcement, chosen := c.needs.Tongue.Announcement()
	if chosen && !c.needs.Link.Send(ctx, announcement) {
		return false
	}
	return c.needs.Link.Send(ctx, c.event)
}

func (c *course) await(ctx context.Context) bool {
	c.needs.Counters.TurnStarted()
	defer func() { c.needs.Files.Drop(c.files) }()
	for {
		event, answering := c.next(ctx)
		if !answering {
			c.needs.Counters.TurnAbandoned()
			return false
		}
		switch {
		case event.T == outbox.EventFiles:
			c.files = c.needs.Files.Gather(c.files, event)
		case event.T == eventwire.EventReply && event.Done:
			c.complete(ctx, c.needs.Recalled(event))
			return true
		default:
			c.relay(ctx, event)
		}
	}
}

func (c *course) next(ctx context.Context) (contracts.Event, bool) {
	select {
	case <-ctx.Done():
		return contracts.Event{}, false
	case <-c.needs.Link.Gone():
		return contracts.Event{}, false
	case event, open := <-c.needs.Link.Frames():
		return event, open
	}
}

func (c *course) relay(ctx context.Context, event contracts.Event) {
	if historywire.IsFrame(event.T) || probewire.IsFrame(event.T) {
		return
	}
	if event.T == eventwire.EventBackendNotice {
		c.needs.Voice.NotifyFromAgent(ctx, event)
		return
	}
	c.recorded.Observe(event)
	c.slot.note(event)
	c.needs.Voice.Show(ctx, event)
	if spent, crossed := c.ceiling.crossedBy(event); crossed {
		c.Interrupt()
		c.needs.Voice.ShowNotice(ctx, c.ceiling.notice(spent))
	}
}

func (c *course) complete(ctx context.Context, event contracts.Event) {
	event = c.recorded.End(ctx, event)
	c.needs.Compaction.Measured(c.recorded.Context())
	shown := c.needs.Voice.Reply(ctx, event, c.files)
	if event.Project != "" {
		c.needs.Project(event.Project)
	}
	c.recorded.Reply(ctx, event, shown.Text)
	c.needs.Backlog.Answer(c.event.TurnID, event.Text)
	c.needs.Counters.TurnCompleted()
	if allowance := c.needs.Allowance(); allowance.Reason != 0 {
		c.tellPaused(ctx, allowance.Reason)
	}
}
