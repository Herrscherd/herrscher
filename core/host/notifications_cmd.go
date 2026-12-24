package host

import (
	"context"
	"encoding/json"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	offWord    = "off"
	verbQuiet  = "quiet"
	flagFrom   = "from"
	flagTo     = "to"
	flagRemind = "remind"
)

type notificationsJSON struct {
	QuietFrom      string `json:"quiet_from"`
	QuietTo        string `json:"quiet_to"`
	QuietActive    bool   `json:"quiet_active"`
	ApprovalRemind string `json:"approval_remind"`
	RemindMin      string `json:"approval_remind_min"`
	RemindMax      string `json:"approval_remind_max"`
}

func approveQuietRun(messages *clitext.Messages, lang languageSource, store *state.State) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		operator := lang()
		if authz.PrincipalFrom(ctx).Session != "" {
			return contracts.Result{}, cli.Phrase(messages.Line(operator, clitext.HostFaultQuietSession, nil), nil)
		}
		if !wantsNotificationChange(input) {
			return contracts.DataResult(notificationsView{settings: store.Notifications()}), nil
		}
		next, err := store.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
			return notificationChange(messages, operator, current, input)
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

func notificationChange(messages *clitext.Messages, lang i18n.Language, current approval.Notifications, input contracts.Input) (approval.Notifications, error) {
	quiet, err := readQuietHours(messages, lang, current.Quiet, input.Get(flagFrom), input.Get(flagTo))
	if err != nil {
		return approval.Notifications{}, err
	}
	remind, err := readReminder(messages, lang, current.Remind, input.Get(flagRemind))
	if err != nil {
		return approval.Notifications{}, err
	}
	return approval.Notifications{Quiet: quiet, Remind: remind}, nil
}

func readQuietHours(messages *clitext.Messages, lang i18n.Language, current approval.QuietHours, rawFrom, rawTo string) (approval.QuietHours, error) {
	switch {
	case rawFrom == "" && rawTo == "":
		return current, nil
	case rawFrom == offWord || rawTo == offWord:
		return approval.QuietHours{}, nil
	case rawFrom == "" || rawTo == "":
		return approval.QuietHours{}, cli.Phrase(messages.Line(lang, clitext.HostFaultQuietPair, nil), nil)
	}
	quiet, err := approval.ParseQuietHours(rawFrom, rawTo)
	if err != nil {
		return approval.QuietHours{}, settingRefusal(messages, lang, err)
	}
	return quiet, nil
}

func readReminder(messages *clitext.Messages, lang i18n.Language, current time.Duration, raw string) (time.Duration, error) {
	if raw == "" {
		return current, nil
	}
	remind, err := approval.ParseReminder(raw)
	if err != nil {
		return 0, settingRefusal(messages, lang, err)
	}
	return remind, nil
}

type notificationsView struct {
	settings approval.Notifications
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
		RemindMin:      approval.MinReminder.String(),
		RemindMax:      approval.MaxWait.String(),
	})
}

func (n notificationsView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	settings := n.settings
	remind := settings.Remind.String()
	start, end := offWord, offWord
	if settings.Quiet.Set {
		start, end = settings.Quiet.From.String(), settings.Quiet.To.String()
	}
	return messages.For(lang).Text(clitext.HostNotifications, clitext.Params{
		clitext.ParamFrom:   start,
		clitext.ParamTo:     end,
		clitext.ParamRemind: remind,
	}), nil
}
