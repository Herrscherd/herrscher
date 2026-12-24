package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/obs"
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
	opts := approvalChoices(approvalID, req)
	prompt := d.hostText(clitext.ApprovalPrompt, requestParams(req))
	hint := d.hostText(clitext.ApprovalHint, map[string]any{clitext.ParamCommand: "approve allow|deny " + approvalID, "Help": "approve allow --help"})
	d.publishApproval(d.approvalEvents(approvalID, req, deadline, streamSubject(req)))
	announcements := d.approvalEvents(approvalID, req, deadline, describeRequest(req))
	d.eachGatewayFor(deliveryAgreement, func(_ int, gateway contracts.GatewaySet) {
		d.announceApproval(ctx, gateway, announcements, prompt, hint, opts)
	})
}

func (d *sessionDriver) announceApproval(ctx context.Context, gateway contracts.GatewaySet, announcements []contracts.Event, prompt, hint string, opts []contracts.Choice) {
	channel := d.renderChannel(gateway)
	if gateway.Gateway != nil {
		conv := contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: channel}
		for idx := range announcements {
			emitApprovalEvent(gateway.Gateway, conv, announcements[idx])
		}
	}
	if mr, ok := gateway.Reader.(contracts.MenuRouter); ok && channel != "" {
		if _, err := mr.RouteMenu(ctx, channel, "", prompt, d.name, opts); err == nil {
			return
		}
	}
	if gateway.Gateway == nil {
		return
	}
	conv := contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: channel}
	obs.LogCleanup(contracts.Degrade(gateway.Gateway).Menu(ctx, conv, "", prompt+hint, opts))
}

func (d *sessionDriver) approvalEvents(approvalID string, req approval.Request, deadline time.Time, subject string) []contracts.Event {
	events := []contracts.Event{{T: eventwire.EventApproval, Value: approvalID, Text: approvalDeadlineText(deadline)}}
	if risk, ok := d.verdict(req); ok {
		events = append(events, contracts.Event{T: eventwire.EventApprovalRisk, Value: approvalID, Text: risk.String()})
	}
	return append(events, contracts.Event{T: eventwire.EventApprovalSubject, Value: approvalID, Text: subject})
}

func approvalDeadline(deadline time.Time) time.Time {
	return deadline.UTC().Truncate(time.Second)
}

func approvalDeadlineText(deadline time.Time) string {
	return approvalDeadline(deadline).Format(time.RFC3339)
}

func (d *sessionDriver) publishApproval(events []contracts.Event) {
	if d.emitTap == nil {
		return
	}
	for idx := range events {
		d.emitTap(events[idx])
	}
}

func answerPublisher(sessions *sessionTable, session, approvalID string) func(outcome string) {
	driver := sessions.approvalDriver(session)
	if driver == nil {
		return func(string) {}
	}
	return func(outcome string) {
		driver.publishApproval([]contracts.Event{{T: eventwire.EventApprovalAnswered, Value: approvalID, Text: outcome}})
	}
}

const (
	approvalExpired = protocol.ApprovalOutcomeExpired
	approvalEnded   = protocol.ApprovalOutcomeEnded
)

func displayedSubject(req approval.Request) string {
	if req.Tool != approval.VerbTool {
		return cli.RedactCommand(req.Subject)
	}
	if req.Shown == "" {
		return cli.RedactedValue
	}
	return req.Shown
}

func streamSubject(req approval.Request) string {
	subject := displayedSubject(req)
	if subject == "" {
		return clip(req.Tool)
	}
	return clip(req.Tool + "(" + subject + ")")
}

func emitApprovalEvent(gateway contracts.Gateway, conv contracts.Conversation, event contracts.Event) {
	switch sink := gateway.(type) {
	case contracts.RoutedEventSink:
		sink.EmitTo(conv, event)
	case contracts.EventSink:
		sink.Emit(event)
	}
}

func askApprovalOn(ctx context.Context, sessions *sessionTable, session, approvalID string, req approval.Request, deadline time.Time) {
	driver := sessions.approvalDriver(session)
	if driver == nil {
		return
	}
	driver.askApproval(ctx, approvalID, req, deadline)
}

func (d *sessionDriver) remindApproval(ctx context.Context, approvalID string) {
	notice := contracts.Notice{Code: contracts.CodeApprovalReminder, Args: []contracts.Arg{contracts.Text(clitext.ParamName, d.name), contracts.Text("Approval", approvalID)}}
	d.eachGatewayFor(deliveryAgreement, func(index int, gateway contracts.GatewaySet) {
		if gateway.Gateway != nil {
			d.enqueueNotice(ctx, index, gateway, notice, true)
		}
	})
}
