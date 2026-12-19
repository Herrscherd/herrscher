package host

import (
	"context"
	"encoding/json"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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

func approveQuietVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New(nsApprove, verbQuiet).Access(nsApprove, contracts.LevelAdmin).
		Help(clitext.CmdHelpApproveQuiet).
		ValueParam(flagFrom, clitext.CmdParamApproveQuietFrom, false).
		ValueParam(flagTo, clitext.CmdParamApproveQuietTo, false).
		ValueParam(flagRemind, clitext.CmdParamApproveQuietRemind, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			operator := lang()
			if principalOf(ctx).Session != "" {
				return contracts.Result{}, localizedHostError{text: renderText(cliMessages, operator, clitext.HostFaultQuietSession, nil)}
			}
			if !wantsNotificationChange(input) {
				return cli.Data(renderNotifications(cliMessages, operator, store.Notifications(), input.JSON))
			}
			next, err := store.ChangeNotifications(func(current state.Notifications) (state.Notifications, error) {
				return notificationChange(cliMessages, operator, current, input)
			})
			if err != nil {
				return contracts.Result{}, err
			}
			return cli.Data(renderNotifications(cliMessages, operator, next, input.JSON))
		})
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
		return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultQuietPair, nil)}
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
		return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultQuietTime, clitext.Params{clitext.ParamValue: rawTo})}
	}
	next.Quiet = state.QuietHours{From: start, To: end, Set: true}
	return nil
}

func parseQuietTime(cliMessages *clitext.Messages, lang i18n.Language, raw string) (state.ClockTime, error) {
	clock, err := state.ParseClockTime(raw)
	if err != nil {
		return 0, localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultQuietTime, clitext.Params{clitext.ParamValue: raw}), cause: err}
	}
	return clock, nil
}

func applyRemind(next *state.Notifications, cliMessages *clitext.Messages, lang i18n.Language, raw string) error {
	if raw == "" {
		return nil
	}
	remind, err := time.ParseDuration(raw)
	if err != nil || (remind != 0 && (remind < remindFloor || remind > approvalWaitCeiling())) {
		return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultQuietRemind, clitext.Params{
			clitext.ParamValue: raw,
			clitext.ParamMax:   approvalWaitCeiling().String(),
		}), cause: err}
	}
	next.Remind = remind
	return nil
}

func renderNotifications(cliMessages *clitext.Messages, lang i18n.Language, settings state.Notifications, asJSON bool) (string, error) {
	remind := settings.Remind.String()
	if asJSON {
		var quietFrom, quietTo string
		if settings.Quiet.Set {
			quietFrom, quietTo = settings.Quiet.From.String(), settings.Quiet.To.String()
		}
		encoded, err := json.Marshal(notificationsJSON{
			QuietFrom:      quietFrom,
			QuietTo:        quietTo,
			QuietActive:    settings.Quiet.Contains(time.Now()),
			ApprovalRemind: remind,
			RemindMin:      remindFloor.String(),
			RemindMax:      approvalWaitCeiling().String(),
		})
		return string(encoded), err
	}
	start, end := offWord, offWord
	if settings.Quiet.Set {
		start, end = settings.Quiet.From.String(), settings.Quiet.To.String()
	}
	return replyText(cliMessages, lang).Text(clitext.HostNotifications, clitext.Params{
		clitext.ParamFrom:   start,
		clitext.ParamTo:     end,
		clitext.ParamRemind: remind,
	}), nil
}
