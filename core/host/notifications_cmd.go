package host

import (
	"context"
	"encoding/json"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	offWord     = "off"
	verbQuiet   = "quiet"
	flagFrom    = "from"
	flagTo      = "to"
	flagRemind  = "remind"
	remindFloor = state.MinApprovalRemind
)

type notificationsJSON struct {
	QuietFrom      string `json:"quiet_from"`
	QuietTo        string `json:"quiet_to"`
	QuietActive    bool   `json:"quiet_active"`
	ApprovalRemind string `json:"approval_remind"`
	RemindMin      string `json:"approval_remind_min"`
	RemindMax      string `json:"approval_remind_max"`
}

func approveQuietRun(cliMessages *clitext.Messages, lang languageSource, store *state.State) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		operator := lang()
		if authz.PrincipalFrom(ctx).Session != "" {
			return contracts.Result{}, localizedHostError{text: cliMessages.Line(operator, clitext.HostFaultQuietSession, nil)}
		}
		if !wantsNotificationChange(input) {
			return contracts.DataResult(notificationsView{settings: store.Notifications()}), nil
		}
		next, err := store.ChangeNotifications(func(current state.Notifications) (state.Notifications, error) {
			return notificationChange(cliMessages, operator, current, input)
		})
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(notificationsView{settings: next}), nil
	}
}

func wantsNotificationChange(input contracts.Input) bool {
	return input.Get(flagFrom) != "" || input.Get(flagTo) != "" || input.Get(flagRemind) != ""
}

func notificationChange(cliMessages *clitext.Messages, lang i18n.Language, current state.Notifications, input contracts.Input) (state.Notifications, error) {
	next := current
	if err := applyQuiet(&next, cliMessages, lang, input.Get(flagFrom), input.Get(flagTo)); err != nil {
		return state.Notifications{}, err
	}
	if err := applyRemind(&next, cliMessages, lang, input.Get(flagRemind)); err != nil {
		return state.Notifications{}, err
	}
	return next, nil
}

func applyQuiet(next *state.Notifications, cliMessages *clitext.Messages, lang i18n.Language, rawFrom, rawTo string) error {
	if rawFrom == "" && rawTo == "" {
		return nil
	}
	if rawFrom == offWord || rawTo == offWord {
		next.Quiet = state.QuietHours{}
		return nil
	}
	if rawFrom == "" || rawTo == "" {
		return localizedHostError{text: cliMessages.Line(lang, clitext.HostFaultQuietPair, nil)}
	}
	start, err := parseQuietTime(cliMessages, lang, rawFrom)
	if err != nil {
		return err
	}
	end, err := parseQuietTime(cliMessages, lang, rawTo)
	if err != nil {
		return err
	}
	if start == end {
		return localizedHostError{text: cliMessages.Line(lang, clitext.HostFaultQuietTime, clitext.Params{clitext.ParamValue: rawTo})}
	}
	next.Quiet = state.QuietHours{From: start, To: end, Set: true}
	return nil
}

func parseQuietTime(cliMessages *clitext.Messages, lang i18n.Language, raw string) (state.ClockTime, error) {
	clock, err := state.ParseClockTime(raw)
	if err != nil {
		return 0, localizedHostError{text: cliMessages.Line(lang, clitext.HostFaultQuietTime, clitext.Params{clitext.ParamValue: raw}), cause: err}
	}
	return clock, nil
}

func applyRemind(next *state.Notifications, cliMessages *clitext.Messages, lang i18n.Language, raw string) error {
	if raw == "" {
		return nil
	}
	remind, err := time.ParseDuration(raw)
	if err != nil || !state.ValidApprovalRemind(remind) {
		return localizedHostError{
			text: cliMessages.Line(lang, clitext.HostFaultQuietRemind, clitext.Params{
				clitext.ParamValue: raw,
				clitext.ParamMax:   approvalWaitCeiling().String(),
			}),
			cause: err,
		}
	}
	next.Remind = remind
	return nil
}

type notificationsView struct {
	settings state.Notifications
}

func (n notificationsView) MarshalJSON() ([]byte, error) {
	var quietFrom, quietTo string
	if n.settings.Quiet.Set {
		quietFrom, quietTo = n.settings.Quiet.From.String(), n.settings.Quiet.To.String()
	}
	return json.Marshal(notificationsJSON{
		QuietFrom:      quietFrom,
		QuietTo:        quietTo,
		QuietActive:    n.settings.Quiet.Contains(time.Now()),
		ApprovalRemind: n.settings.Remind.String(),
		RemindMin:      remindFloor.String(),
		RemindMax:      approvalWaitCeiling().String(),
	})
}

func (n notificationsView) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	settings := n.settings
	remind := settings.Remind.String()
	start, end := offWord, offWord
	if settings.Quiet.Set {
		start, end = settings.Quiet.From.String(), settings.Quiet.To.String()
	}
	return cliMessages.For(lang).Text(clitext.HostNotifications, clitext.Params{
		clitext.ParamFrom:   start,
		clitext.ParamTo:     end,
		clitext.ParamRemind: remind,
	}), nil
}
