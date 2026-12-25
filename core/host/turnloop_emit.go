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

func (d *sessionDriver) announceLanguage(ctx context.Context) bool {
	if d.language == nil {
		return true
	}
	return d.sendToBridge(ctx, contracts.Event{T: eventwire.EventLanguage, Value: languageTag(d.language())})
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

func (d *sessionDriver) emitToGateway(ctx context.Context, index int, gateway contracts.GatewaySet, event contracts.Event) {
	kind := gateway.Gateway.Manifest().Kind
	if d.releasedKind(kind) {
		d.noticeLog.Warn("event for a gateway no longer followed not sent", keySession, d.name, "gateway", kind, "event", event.T)
		d.countReleasedDrop(lostTexts(event))
		return
	}
	channel := d.renderChannel(gateway)
	if rs, ok := gateway.Gateway.(contracts.RoutedEventSink); ok {
		rs.EmitTo(contracts.Conversation{Gateway: kind, ID: channel}, event)
		return
	}
	if sink, ok := gateway.Gateway.(contracts.EventSink); ok {
		sink.Emit(event)
		return
	}
	key := strconv.Itoa(index) + ":" + kind + ":" + channel
	renderer := d.renderers[key]
	if renderer == nil {
		renderer = newGatewayRenderer(gateway.Gateway, channel)
		d.renderers[key] = renderer
	}
	renderer.handle(ctx, event)
}

func outsideBoundGateways(origin contracts.Conversation, gws []contracts.GatewaySet) bool {
	if origin.Gateway == "" {
		return false
	}
	for _, g := range gws {
		if g.Gateway != nil && g.Gateway.Manifest().Kind == origin.Gateway {
			return false
		}
	}
	return true
}

func gatewayChannel(gateway contracts.GatewaySet) string {
	if gateway.Reader != nil {
		return gateway.Reader.DefaultChannel()
	}
	return ""
}

func (d *sessionDriver) renderChannel(gateway contracts.GatewaySet) string {
	if gateway.Gateway != nil {
		if salon := d.salonOf(gateway.Gateway.Manifest().Kind); salon != "" {
			return salon
		}
	}
	if d.channel != "" {
		return d.channel
	}
	return gatewayChannel(gateway)
}
