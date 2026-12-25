package host

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func followedBy(gateways ...contracts.GatewaySet) *audience.Audience {
	return audience.New("", audience.Following{Gateways: gateways})
}

func delivering(driver *sessionDriver) *sessionDriver {
	if driver.noticeLog == nil {
		driver.noticeLog = slog.New(slog.DiscardHandler)
	}
	driver.deliverThrough(driver.quiet)
	if driver.salons == nil {
		driver.salons = driver.salonListener()
	}
	if driver.signIns == nil {
		driver.signIns = signinwait.Open()
	}
	if driver.files == nil {
		driver.files = outfiles.NewBox(outfiles.Needs{Log: discardLogger()})
	}
	if driver.compaction == nil {
		driver.compactWith(&compaction.Policy{}, neverCompacted)
	}
	return driver
}

func listenTo(driver *sessionDriver, gateways ...contracts.GatewaySet) {
	driver.audience = followedBy(gateways...)
	driver.deliverThrough(driver.quiet)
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
	driver.deliverThrough(driver.quiet)
}

func holdChatToAgreements(driver *sessionDriver) {
	driver.audience.Bind(audience.Following{Gateways: followersOf(driver), Levels: map[string]string{"chat": audience.LevelAgreements}})
}

func pinnedSource(kind, channel string, reader contracts.ChannelReader) audience.Source {
	return audience.Source{Kind: kind, Feed: audience.Feed{Reader: reader, Channel: channel, Pinned: true}}
}
