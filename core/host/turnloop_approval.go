package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func (d *sessionDriver) remember(req approval.Request) {
	d.grantMu.Lock()
	defer d.grantMu.Unlock()
	if d.grants == nil {
		d.grants = make(map[approval.Request]bool)
	}
	d.grants[req] = true
}

func (d *sessionDriver) remembered(req approval.Request) bool {
	d.grantMu.Lock()
	defer d.grantMu.Unlock()
	return d.grants[req]
}

func (d *sessionDriver) verdict(req approval.Request) (approval.Risk, bool) {
	d.grantMu.Lock()
	defer d.grantMu.Unlock()
	risk, ok := d.verdicts[req]
	return risk, ok
}

func (d *sessionDriver) setVerdict(req approval.Request, risk approval.Risk) {
	d.grantMu.Lock()
	defer d.grantMu.Unlock()
	if d.verdicts == nil {
		d.verdicts = make(map[approval.Request]approval.Risk)
	}
	d.verdicts[req] = risk
}

func (d *sessionDriver) askApproval(ctx context.Context, approvalID string, req approval.Request, deadline time.Time) {
	asked := approvalview.Asked{ID: approvalID, Request: req, Deadline: deadline}
	if risk, rated := d.verdict(req); rated {
		asked.Risk = &risk
	}
	choices := approvalview.Choices(approvalID, req)
	prompt := d.hostText(clitext.ApprovalPrompt, clitext.Params{clitext.ParamRequest: approvalview.Describe(req)})
	hint := d.hostText(clitext.ApprovalHint, map[string]any{clitext.ParamCommand: "approve allow|deny " + approvalID, "Help": "approve allow --help"})
	d.publishApproval(asked.StreamEvents())
	announcements := asked.AnswererEvents()
	for _, room := range d.audience.Rooms(audience.Agreement) {
		d.announceApproval(ctx, room, announcements, prompt, hint, choices)
	}
}

func (d *sessionDriver) announceApproval(ctx context.Context, room audience.Room, announcements []contracts.Event, prompt, hint string, opts []contracts.Choice) {
	conv := d.audience.Conversation(room)
	if room.Gateway != nil {
		for idx := range announcements {
			emitApprovalEvent(room.Gateway, conv, announcements[idx])
		}
	}
	if mr, ok := room.Reader.(contracts.MenuRouter); ok && conv.ID != "" {
		if _, err := mr.RouteMenu(ctx, conv.ID, "", prompt, d.name, opts); err == nil {
			return
		}
	}
	if room.Gateway == nil {
		return
	}
	obs.LogCleanup(contracts.Degrade(room.Gateway).Menu(ctx, conv, "", prompt+hint, opts))
}

func (d *sessionDriver) publishApproval(events []contracts.Event) {
	if d.emitTap == nil {
		return
	}
	for idx := range events {
		d.emitTap(events[idx])
	}
}

func emitApprovalEvent(gateway contracts.Gateway, conv contracts.Conversation, event contracts.Event) {
	switch sink := gateway.(type) {
	case contracts.RoutedEventSink:
		sink.EmitTo(conv, event)
	case contracts.EventSink:
		sink.Emit(event)
	}
}

func (d *sessionDriver) remindApproval(ctx context.Context, approvalID string) {
	notice := contracts.Notice{Code: contracts.CodeApprovalReminder, Args: []contracts.Arg{contracts.Text(clitext.ParamName, d.name), contracts.Text("Approval", approvalID)}}
	for _, room := range d.audience.Rooms(audience.Agreement) {
		if room.Gateway != nil {
			d.enqueueNotice(ctx, room, notice, true)
		}
	}
}
