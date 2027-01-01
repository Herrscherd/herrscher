package approvecmd

import (
	"cmp"
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const quietOff = "off"

func (c commands) quiet(ctx context.Context, input command.Input) (contracts.Result, error) {
	if authz.PrincipalFrom(ctx).Session != "" {
		return contracts.Result{}, c.refused(clitext.HostFaultQuietSession)
	}
	if !namesAny(input, paramFrom, paramTo, paramRemind) {
		return contracts.DataResult(notificationsViewOf(c.Settings.Notifications(), c.Now())), nil
	}
	next, err := c.Settings.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
		return c.notificationChange(current, input)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(notificationsViewOf(next, c.Now())), nil
}

func (c commands) notificationChange(current approval.Notifications, input command.Input) (approval.Notifications, error) {
	quiet, err := c.quietChange(current.Quiet, input.Get(paramFrom), input.Get(paramTo))
	if err != nil {
		return approval.Notifications{}, err
	}
	remind := current.Remind
	if raw := input.Get(paramRemind); raw != "" {
		remind, err = approval.ParseReminder(raw)
	}
	if err != nil {
		return approval.Notifications{}, err
	}
	return approval.Notifications{Quiet: quiet, Remind: remind}, nil
}

func (c commands) quietChange(current approval.QuietHours, rawFrom, rawTo string) (approval.QuietHours, error) {
	switch {
	case rawFrom == "" && rawTo == "":
		return current, nil
	case rawFrom == quietOff || rawTo == quietOff:
		return approval.QuietHours{}, nil
	case rawFrom == "" || rawTo == "":
		return approval.QuietHours{}, c.refused(clitext.HostFaultQuietPair)
	}
	return approval.ParseQuietHours(rawFrom, rawTo)
}

type notificationsView struct {
	QuietFrom      string `json:"quiet_from"`
	QuietTo        string `json:"quiet_to"`
	QuietActive    bool   `json:"quiet_active"`
	ApprovalRemind string `json:"approval_remind"`
	RemindMin      string `json:"approval_remind_min"`
	RemindMax      string `json:"approval_remind_max"`
}

func notificationsViewOf(settings approval.Notifications, now time.Time) notificationsView {
	view := notificationsView{
		QuietActive:    settings.Quiet.Contains(now),
		ApprovalRemind: settings.Remind.String(),
		RemindMin:      approval.MinReminder.String(),
		RemindMax:      approval.MaxWait.String(),
	}
	if settings.Quiet.Set {
		view.QuietFrom, view.QuietTo = settings.Quiet.From.String(), settings.Quiet.To.String()
	}
	return view
}

func (v notificationsView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return messages.For(lang).Text(clitext.HostNotifications, clitext.Params{
		clitext.ParamFrom:   cmp.Or(v.QuietFrom, quietOff),
		clitext.ParamTo:     cmp.Or(v.QuietTo, quietOff),
		clitext.ParamRemind: v.ApprovalRemind,
	}), nil
}
