package audience

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type postingGateway struct {
	gateway.Gateway

	kind   string
	hosts  []string
	posted []string
	places []contracts.Conversation
}

func (g *postingGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, AttachmentHosts: g.hosts}
}

func (g *postingGateway) Post(_ context.Context, conversation contracts.Conversation, text string) (contracts.MessageID, error) {
	g.posted = append(g.posted, text)
	g.places = append(g.places, conversation)
	return "", nil
}

type sinkGateway struct {
	postingGateway

	emitted []contracts.Event
}

func (g *sinkGateway) Emit(event contracts.Event) {
	g.emitted = append(g.emitted, event)
}

type routedGateway struct {
	postingGateway

	routed []contracts.Conversation
}

func (g *routedGateway) EmitTo(conversation contracts.Conversation, _ contracts.Event) {
	g.routed = append(g.routed, conversation)
}

type homeReader struct {
	gateway.ChannelReader

	home string
}

func (r *homeReader) DefaultChannel() string { return r.home }

func setOf(kind string) plugin.GatewaySet {
	return plugin.GatewaySet{Gateway: &postingGateway{kind: kind}}
}

func readingSet(kind string, reader gateway.ChannelReader) plugin.GatewaySet {
	return plugin.GatewaySet{Gateway: &postingGateway{kind: kind}, Reader: reader}
}

func onlyRoom(audience *Audience) Room {
	return audience.Rooms(Agreement)[0]
}
