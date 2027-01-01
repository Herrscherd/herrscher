// Package audience knows who follows a session: through which gateways, in
// which salon, how closely, and how an event reaches one of them.
package audience

import (
	"maps"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// Following is what a session is followed by at one moment. Levels and Salons
// are keyed by gateway kind.
type Following struct {
	Gateways []plugin.GatewaySet
	Levels   map[string]string
	Salons   map[string]string
	Enabled  func(kind string) bool
}

// Room is one follower of the session. A gateway kind keeps its places for the
// whole life of the session, handed out in the order its gateways are bound.
type Room struct {
	plugin.GatewaySet

	Place int
}

// Kind returns the kind of the gateway of the room, empty when it has none.
func (r *Room) Kind() string {
	return kindOf(r.Gateway)
}

// Audience is the followers of one session. It is safe for concurrent use.
type Audience struct {
	channel string

	mu       sync.RWMutex
	places   places
	rooms    []Room
	levels   map[string]string
	salons   map[string]string
	enabled  func(kind string) bool
	released map[string]bool
	hosts    map[string]bool
}

// New returns the audience of a session whose shared channel is channel, empty
// when every gateway shows it in its own.
func New(channel string, following Following) *Audience {
	audience := &Audience{channel: channel, places: make(places), released: make(map[string]bool)}
	audience.Bind(following)
	return audience
}

// Bind replaces the followers. A gateway kind that leaves is released: nothing
// reaches it until it follows again.
func (a *Audience) Bind(following Following) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for index := range a.rooms {
		if kind := a.rooms[index].Kind(); kind != "" {
			a.released[kind] = true
		}
	}
	a.rooms = a.places.seat(following.Gateways)
	for index := range a.rooms {
		delete(a.released, a.rooms[index].Kind())
	}
	a.levels = maps.Clone(following.Levels)
	a.salons = maps.Clone(following.Salons)
	a.enabled = following.Enabled
	a.hosts = attachmentHosts(following.Gateways)
}

// Rooms returns the followers that receive what belongs to class.
func (a *Audience) Rooms(class Class) []Room {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return slices.DeleteFunc(slices.Clone(a.rooms), func(room Room) bool {
		return !a.openLocked(room.Kind()) || !admits(a.levels[room.Kind()], class)
	})
}

// Open reports whether the gateway of kind is switched on.
func (a *Audience) Open(kind string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.openLocked(kind)
}

func (a *Audience) openLocked(kind string) bool {
	return a.enabled == nil || a.enabled(kind)
}

// First returns the first follower that has a gateway to speak through.
func (a *Audience) First() (Room, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for index := range a.rooms {
		if a.rooms[index].Gateway != nil && a.openLocked(a.rooms[index].Kind()) {
			return a.rooms[index], true
		}
	}
	return Room{}, false
}

// Follows reports whether a gateway of that kind follows the session.
func (a *Audience) Follows(kind string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return slices.ContainsFunc(a.rooms, func(room Room) bool {
		return room.Gateway != nil && room.Kind() == kind && a.openLocked(kind)
	})
}

// Released reports whether a gateway of that kind followed the session and no
// longer does.
func (a *Audience) Released(kind string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.released[kind]
}

// AttachmentHosts returns the hosts the followers declare for their
// attachments, in lower case.
func (a *Audience) AttachmentHosts() map[string]bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return maps.Clone(a.hosts)
}

// Conversation returns where the room shows the session now.
func (a *Audience) Conversation(room Room) contracts.Conversation {
	return contracts.Conversation{Gateway: room.Kind(), ID: a.channelOf(room)}
}

func (a *Audience) channelOf(room Room) string {
	if channel := a.pinnedChannel(room.Kind()); channel != "" {
		return channel
	}
	return HomeChannel(room.GatewaySet)
}

func (a *Audience) pinnedChannel(kind string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.pinnedChannelLocked(kind)
}

func (a *Audience) pinnedChannelLocked(kind string) string {
	if salon := a.salons[kind]; salon != "" {
		return salon
	}
	return a.channel
}

// HomeChannel returns the channel a gateway shows things in by itself, empty
// when it reads none.
func HomeChannel(set plugin.GatewaySet) string {
	if set.Reader == nil {
		return ""
	}
	return set.Reader.DefaultChannel()
}

func kindOf(chatGateway gateway.Gateway) string {
	if chatGateway == nil {
		return ""
	}
	return chatGateway.Manifest().Kind
}

func attachmentHosts(sets []plugin.GatewaySet) map[string]bool {
	hosts := make(map[string]bool)
	for _, set := range sets {
		if set.Gateway == nil {
			continue
		}
		for _, declared := range set.Gateway.Manifest().AttachmentHosts {
			if host := strings.ToLower(strings.TrimSpace(declared)); host != "" {
				hosts[host] = true
			}
		}
	}
	return hosts
}
