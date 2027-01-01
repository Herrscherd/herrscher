package audience

import (
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

// Feed is one channel to read. It is pinned when the session chose the channel,
// not the gateway.
type Feed struct {
	Reader  gateway.ChannelReader
	Channel string
	Pinned  bool
}

// Source is a feed and the kind of the gateway its messages come from.
type Source struct {
	Feed

	Kind string
}

// Sources returns what must be read to hear the followers, each feed once even
// when several gateways share it.
func (a *Audience) Sources() []Source {
	a.mu.RLock()
	defer a.mu.RUnlock()
	heard := make(map[Feed]bool)
	var sources []Source
	for index := range a.rooms {
		room := &a.rooms[index]
		if room.Reader == nil || !a.openLocked(room.Kind()) {
			continue
		}
		feed := a.feedLocked(room)
		if heard[feed] {
			continue
		}
		heard[feed] = true
		sources = append(sources, Source{Feed: feed, Kind: room.Kind()})
	}
	return sources
}

func (a *Audience) feedLocked(room *Room) Feed {
	if channel := a.pinnedChannelLocked(room.Kind()); channel != "" {
		return Feed{Reader: room.Reader, Channel: channel, Pinned: true}
	}
	return Feed{Reader: room.Reader, Channel: HomeChannel(room.GatewaySet)}
}
