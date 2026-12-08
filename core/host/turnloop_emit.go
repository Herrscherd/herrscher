package host

import (
	"context"
	"slices"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) currentLanguage() i18n.Language {
	if d.language == nil {
		return 0
	}
	return d.language()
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
	if d.activeTurnID != "" {
		event.SessionIncarnation = d.incarnation
		event.TurnID = d.activeTurnID
		event.Agent = d.agent
		return event
	}
	event.SessionIncarnation = ""
	event.TurnID = d.pickTurnID
	event.Agent = ""
	return event
}

func (d *sessionDriver) eachGateway(visit func(index int, gateway contracts.GatewaySet)) {
	for index, gateway := range d.gateways {
		visit(index, gateway)
	}
}

func (d *sessionDriver) emitToGateway(ctx context.Context, index int, gateway contracts.GatewaySet, event contracts.Event) {
	if rs, ok := gateway.Gateway.(contracts.RoutedEventSink); ok {
		rs.EmitTo(contracts.Conversation{
			Gateway: gateway.Gateway.Manifest().Kind,
			ID:      d.renderChannel(gateway),
		}, event)
		return
	}
	if sink, ok := gateway.Gateway.(contracts.EventSink); ok {
		sink.Emit(event)
		return
	}
	key := strconv.Itoa(index) + ":" + gateway.Gateway.Manifest().Kind
	renderer := d.renderers[key]
	if renderer == nil {
		renderer = newGatewayRenderer(gateway.Gateway, d.renderChannel(gateway))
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
	return slices.ContainsFunc(d.gateways, func(gateway contracts.GatewaySet) bool {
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
	for _, gateway := range d.gateways {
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

func (d *sessionDriver) postForOperator(ctx context.Context, text string, abandon abandonedWait, targets []operatorTarget) ([]operatorPost, bool) {
	var posts []operatorPost
	landed := false
	for _, target := range targets {
		posted, err := target.poster.PostForOperator(ctx, target.conv, text)
		if err != nil {
			d.noticeLog.Warn("operator post failed", keySession, d.name, "gateway", target.conv.Gateway, "err", err)
		}
		if posted == "" {
			continue
		}
		posts = append(posts, operatorPost{poster: target.poster, conv: target.conv, id: posted, token: newRecordToken(), abandon: abandon})
		landed = landed || err == nil
	}
	return posts, landed
}

func (d *sessionDriver) withdrawForOperator(ctx context.Context, posts []operatorPost) []operatorPost {
	var withdrawn []operatorPost
	for _, post := range posts {
		err := post.poster.WithdrawForOperator(ctx, post.conv, post.id)
		if err != nil {
			err = post.poster.WithdrawForOperator(ctx, post.conv, post.id)
		}
		if err != nil {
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

func (d *sessionDriver) postToGateways(ctx context.Context, text string) {
	for _, gateway := range d.gateways {
		if gateway.Gateway == nil {
			continue
		}
		conv := d.gatewayConversation(gateway)
		if _, err := gateway.Gateway.Post(ctx, conv, text); err != nil {
			d.noticeLog.Warn("operator notice not posted", keySession, d.name, "gateway", conv.Gateway, "err", err)
		}
	}
}

func (d *sessionDriver) gatewayRecords(abandon abandonedWait) []operatorPostRecord {
	var records []operatorPostRecord
	for _, gateway := range d.gateways {
		if gateway.Gateway == nil {
			continue
		}
		conv := d.gatewayConversation(gateway)
		records = append(records, operatorPostRecord{Gateway: conv.Gateway, Conversation: conv.ID, Abandon: abandon})
	}
	return records
}

func (d *sessionDriver) postRecordedToGateways(ctx context.Context, text string, abandon abandonedWait) []operatorPost {
	var posts []operatorPost
	for _, gateway := range d.gateways {
		if gateway.Gateway == nil {
			continue
		}
		conv := d.gatewayConversation(gateway)
		posted, err := gateway.Gateway.Post(ctx, conv, text)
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
	if d.channel != "" {
		return d.channel
	}
	return gatewayChannel(gateway)
}
