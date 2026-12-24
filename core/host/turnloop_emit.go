package host

import (
	"context"
	"slices"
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

type operatorPost struct {
	poster  contracts.OperatorPoster
	conv    contracts.Conversation
	id      contracts.MessageID
	token   string
	abandon abandonedWait
}

func (d *sessionDriver) postsForOperator() bool {
	return slices.ContainsFunc(d.noticeGateways(), func(gateway contracts.GatewaySet) bool {
		_, private := contracts.OperatorPosterOf(gateway.Gateway)
		return gateway.Gateway != nil && private
	})
}

type operatorTarget struct {
	poster contracts.OperatorPoster
	conv   contracts.Conversation
}

func (d *sessionDriver) operatorTargets() []operatorTarget {
	var targets []operatorTarget
	for _, gateway := range d.noticeGateways() {
		if gateway.Gateway == nil {
			continue
		}
		poster, private := contracts.OperatorPosterOf(gateway.Gateway)
		if !private {
			continue
		}
		targets = append(targets, operatorTarget{poster: poster, conv: contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: d.renderChannel(gateway)}})
	}
	return targets
}

func (d *sessionDriver) postForOperator(ctx context.Context, notice contracts.Notice, abandon abandonedWait, targets []operatorTarget) ([]operatorPost, bool, error) {
	var posts []operatorPost
	landed := false
	if d.quiet.holds(notice, false) {
		return posts, landed, errHeldByQuietWindow
	}
	lang := d.textLanguage()()
	for _, target := range targets {
		posted, err := target.poster.PostNoticeForOperator(ctx, target.conv, lang, notice)
		if err != nil {
			d.noticeLog.Warn("operator post failed", keySession, d.name, "gateway", target.conv.Gateway, "err", err)
		}
		if posted == "" {
			continue
		}
		posts = append(posts, operatorPost{poster: target.poster, conv: target.conv, id: posted, token: newRecordToken(), abandon: abandon})
		landed = landed || err == nil
	}
	return posts, landed, nil
}

func (d *sessionDriver) withdrawForOperator(ctx context.Context, posts []operatorPost) []operatorPost {
	var withdrawn []operatorPost
	for _, post := range posts {
		if err := withdrawOnce(ctx, post.poster, post.conv, post.id); err != nil {
			d.noticeLog.Warn("operator post not withdrawn", keySession, d.name, "gateway", post.conv.Gateway, "err", err)
			continue
		}
		withdrawn = append(withdrawn, post)
	}
	return withdrawn
}

func (d *sessionDriver) gatewayConversation(gateway contracts.GatewaySet) contracts.Conversation {
	return contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: d.renderChannel(gateway)}
}

func (d *sessionDriver) gatewayRecords(gateways []contracts.GatewaySet, abandon abandonedWait) []operatorPostRecord {
	var records []operatorPostRecord
	for _, gateway := range gateways {
		if gateway.Gateway == nil {
			continue
		}
		conv := d.gatewayConversation(gateway)
		records = append(records, operatorPostRecord{Gateway: conv.Gateway, Conversation: conv.ID, Abandon: abandon})
	}
	return records
}

func (d *sessionDriver) postRecordedToGateways(ctx context.Context, gateways []contracts.GatewaySet, notice contracts.Notice, abandon abandonedWait) []operatorPost {
	var posts []operatorPost
	if d.quiet.holds(notice, false) {
		return posts
	}
	for _, gateway := range gateways {
		if gateway.Gateway == nil {
			continue
		}
		sink, ok := contracts.Degrade(gateway.Gateway).(contracts.NoticeSink)
		conv := d.gatewayConversation(gateway)
		if !ok {
			d.noticeLog.Warn("operator notice not posted: the gateway cannot render a notice", keySession, d.name, "gateway", conv.Gateway)
			continue
		}
		posted, err := sink.Notify(ctx, conv, d.tellLanguage(), notice)
		if err != nil {
			d.noticeLog.Warn("operator notice not posted", keySession, d.name, "gateway", conv.Gateway, "err", err)
			continue
		}
		posts = append(posts, operatorPost{conv: conv, id: posted, token: newRecordToken(), abandon: abandon})
	}
	return posts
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
