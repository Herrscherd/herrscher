package host

import (
	"context"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) currentLanguage() i18n.Language {
	if d.language == nil {
		return 0
	}
	return d.language()
}

func (d *sessionDriver) hostText(key clitext.Key, params clitext.Params) string {
	return d.messages.For(d.textLanguage()()).Text(key, params)
}

func (d *sessionDriver) textLanguage() languageSource {
	return func() i18n.Language {
		if lang := d.currentLanguage(); lang != 0 {
			return lang
		}
		if d.operator != nil {
			return d.operator()
		}
		return 0
	}
}

func (d *sessionDriver) tellLanguage() i18n.Language {
	if lang := d.textLanguage()(); lang != 0 {
		return lang
	}
	return i18n.English
}

func (d *sessionDriver) notifyBackendNotice(ctx context.Context, event contracts.Event) {
	code, err := strconv.ParseUint(event.Value, 10, 16)
	if err != nil {
		d.noticeLog.Warn("backend notice dropped, its code is not a number", keySession, d.name, "value", event.Value)
		return
	}
	d.delivery.Notify(ctx, contracts.Notice{Code: contracts.Code(code)}, nil)
	d.tapEvent(d.stamp(event))
}

func (d *sessionDriver) announceLanguage(ctx context.Context) bool {
	if d.language == nil {
		return true
	}
	return d.link.Send(ctx, contracts.Event{T: eventwire.EventLanguage, Value: languageTag(d.language())})
}

func languageTag(lang i18n.Language) string {
	if lang == 0 {
		return ""
	}
	return lang.String()
}

func (d *sessionDriver) stamp(event contracts.Event) contracts.Event {
	event.Turn = nil
	event.SessionIncarnation = d.incarnation
	turnID, active := d.mark.Current()
	event.TurnID = turnID
	event.Agent = ""
	if active {
		event.Agent = d.agent
	}
	return event
}

func (d *sessionDriver) outsideAudience(origin contracts.Conversation) bool {
	return origin.Gateway != "" && !d.audience.Follows(origin.Gateway)
}
