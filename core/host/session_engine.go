package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

func (d *sessionDriver) turnEngine() *turn.Engine {
	return turn.New(turn.Needs{
		Session:     d.name,
		Link:        d.link,
		Backlog:     d.backlog,
		Voice:       d.voice,
		Signature:   d.signature,
		Tongue:      d.tongue,
		Delivery:    d.delivery,
		Compaction:  d.compaction,
		SignIns:     d.signIns,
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

func (d *sessionDriver) allowance() turn.Allowance {
	verdict := d.gate.Check(d.name)
	return turn.Allowance{Reason: verdict.Reason, Headroom: verdict.Headroom, Capped: verdict.Capped}
}

func (d *sessionDriver) spending() sessionSpending {
	return sessionSpending{session: d.name, model: d.modelNow, keep: d.sink.Usage, log: d.log}
}

func (d *sessionDriver) resolveAttachments(ctx context.Context, message contracts.Message) []string {
	return bridge.ResolveAttachments(ctx, Logger(false).With("component", "bridge"), nil, message, d.name, d.audience.AttachmentHosts())
}

func (d *sessionDriver) settleRecalls(event contracts.Event) contracts.Event {
	d.recalls.Observe(event)
	event.Injected = memory.WithoutKeys(event.Injected)
	return event
}

func (d *sessionDriver) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer d.delivery.Stop(ctx)
	defer cancel()
	d.salons.Start(ctx)
	d.delivery.Start(ctx)
	d.engine.Run(ctx)
}
