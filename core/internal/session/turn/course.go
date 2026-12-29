package turn

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/timeline"
)

type course struct {
	*Engine

	event     contracts.Event
	messageID string
	recorded  *record.Turn
	ceiling   ceiling
	files     contracts.TurnFilesEvent
}

func (c *course) run(ctx context.Context) {
	c.recorded.Begin()
	c.needs.Link.ForgetHangUp()
	if c.send(ctx) && c.await(ctx) {
		return
	}
	c.recorded.Abandon(ctx)
	if _, isInput := c.event.Body.(contracts.InputEvent); isInput {
		c.needs.Voice.Show(ctx, contracts.Event{Body: contracts.AbandonedEvent{MessageID: c.messageID}})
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
		switch body := event.Body.(type) {
		case contracts.TurnFilesEvent:
			c.files = c.needs.Files.Gather(c.files, event)
		case contracts.ReplyEvent:
			c.complete(ctx, c.needs.Recalled(event, body))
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
	if bridgelink.IsAnswer(event.Body) {
		return
	}
	if _, isNotice := event.Body.(contracts.BackendNoticeEvent); isNotice {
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

func (c *course) complete(ctx context.Context, reply contracts.ReplyEvent) {
	reply = c.recorded.End(ctx, reply)
	c.needs.Compaction.Measured(c.recorded.Context())
	shown := c.needs.Voice.Reply(ctx, contracts.Event{Body: reply}, c.files)
	if reply.Project != "" {
		c.needs.Project(reply.Project)
	}
	c.recorded.Reply(ctx, reply, timeline.TextOf(shown.Body))
	c.needs.Backlog.Answer(c.event.TurnID, reply.Text)
	c.needs.Counters.TurnCompleted()
	if allowance := c.needs.Allowance(); allowance.Reason != 0 {
		c.tellPaused(ctx, allowance.Reason)
	}
}
