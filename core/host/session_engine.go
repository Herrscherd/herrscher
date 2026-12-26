package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

func (d *live.Session) turnEngine() *turn.Engine {
	return turn.New(turn.Needs{
		Session:     d.Name,
		Link:        d.link,
		Backlog:     d.Backlog,
		Voice:       d.Voice,
		Signature:   d.Signature,
		Tongue:      d.Tongue,
		Delivery:    d.Delivery,
		Compaction:  d.Compaction,
		SignIns:     d.SignIns,
		Book:        d.openBook(d.modelNow, d.spending()),
		Files:       d.files,
		Allowance:   d.allowance,
		KeepsAccess: d.keepsAccess,
		Attachments: d.resolveAttachments,
		Recalled:    d.settleRecalls,
		Project:     d.sink.Project,
		Begun:       d.renewLease,
		Identify:    newTurnID,
		Counters:    d.metrics,
		Log:         d.log,
	})
}

func (d *live.Session) allowance() turn.Allowance {
	verdict := d.gate.Check(d.Name)
	return turn.Allowance{Reason: verdict.Reason, Headroom: verdict.Headroom, Capped: verdict.Capped}
}

func (d *live.Session) spending() sessionSpending {
	return sessionSpending{session: d.Name, model: d.modelNow, keep: d.sink.Usage, log: d.log}
}

func (d *live.Session) resolveAttachments(ctx context.Context, message contracts.Message) []string {
	return bridge.ResolveAttachments(ctx, Logger(false).With("component", "bridge"), nil, message, d.Name, d.Audience.AttachmentHosts())
}

func (d *live.Session) settleRecalls(event contracts.Event) contracts.Event {
	d.recalls.Observe(event)
	event.Injected = memory.WithoutKeys(event.Injected)
	return event
}

func (d *live.Session) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer d.Delivery.Stop(ctx)
	defer cancel()
	d.salons.Start(ctx)
	d.Delivery.Start(ctx)
	d.Engine.Run(ctx)
}
