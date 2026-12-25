package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func (d *sessionDriver) completeTurn(ctx context.Context, event contracts.Event, files outbox.Frame) {
	event = d.recorded.End(ctx, event)
	d.compaction.Measured(d.recorded.Context())
	shown := d.voice.Reply(ctx, event, files)
	if d.sink.Project != nil && event.Project != "" {
		d.sink.Project(event.Project)
	}
	d.recorded.Reply(ctx, event, shown.Text)
	d.backlog.Answer(d.currentTurnID(), event.Text)
	d.metrics.TurnCompleted()
	if verdict := d.gate.Check(d.name); verdict.Reason != 0 {
		d.emitPaused(ctx, verdict.Reason)
	}
}
