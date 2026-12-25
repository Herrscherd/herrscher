package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func followedBy(gateways ...contracts.GatewaySet) *audience.Audience {
	return audience.New("", audience.Following{Gateways: gateways})
}

func roomAt(place int, gateway contracts.Gateway) audience.Room {
	return audience.Room{GatewaySet: contracts.GatewaySet{Gateway: gateway}, Place: place}
}

func followersOf(driver *sessionDriver) []contracts.GatewaySet {
	rooms := driver.audience.Rooms(audience.Agreement)
	sets := make([]contracts.GatewaySet, 0, len(rooms))
	for _, room := range rooms {
		sets = append(sets, room.GatewaySet)
	}
	return sets
}

func shareChannel(driver *sessionDriver, channel string) {
	driver.audience = audience.New(channel, audience.Following{Gateways: followersOf(driver)})
}

func holdToAgreements(driver *sessionDriver, kind string) {
	driver.audience.Bind(audience.Following{Gateways: followersOf(driver), Levels: map[string]string{kind: audience.LevelAgreements}})
}

func releaseGateway(driver *sessionDriver, gone contracts.Gateway) {
	staying := followersOf(driver)
	driver.audience.Bind(audience.Following{Gateways: append(followersOf(driver), contracts.GatewaySet{Gateway: gone})})
	driver.audience.Bind(audience.Following{Gateways: staying})
}

func pinnedSource(kind, channel string, reader contracts.ChannelReader) audience.Source {
	return audience.Source{Kind: kind, Feed: audience.Feed{Reader: reader, Channel: channel, Pinned: true}}
}
