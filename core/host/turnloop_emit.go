package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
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
	if d.activeTurnID != "" {
		event.TurnID = d.activeTurnID
		event.Agent = d.agent
		return event
	}
	event.TurnID = d.pickTurnID
	event.Agent = ""
	return event
}

func (d *sessionDriver) emitTo(ctx context.Context, room audience.Room, event contracts.Event) {
	if d.audience.Emit(ctx, room, event) {
		return
	}
	d.noticeLog.Warn("event for a gateway no longer followed not sent", keySession, d.name, "gateway", room.Kind(), "event", event.T)
	d.countReleasedDrop(lostTexts(event))
}

func (d *sessionDriver) outsideAudience(origin contracts.Conversation) bool {
	return origin.Gateway != "" && !d.audience.Follows(origin.Gateway)
}
