package audience

import (
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const noPlace = -1

type places map[string]int

func (p places) seat(sets []contracts.GatewaySet) []Room {
	ranks := make(map[string]int)
	rooms := make([]Room, 0, len(sets))
	for _, set := range sets {
		room := Room{GatewaySet: set, Place: noPlace}
		if kind := room.Kind(); set.Gateway != nil {
			room.Place = p.of(kind + "#" + strconv.Itoa(ranks[kind]))
			ranks[kind]++
		}
		rooms = append(rooms, room)
	}
	return rooms
}

func (p places) of(identity string) int {
	place, known := p[identity]
	if !known {
		place = len(p)
		p[identity] = place
	}
	return place
}
