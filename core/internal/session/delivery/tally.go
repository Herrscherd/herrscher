package delivery

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

type loss struct {
	room  audience.Room
	count int
}

type tally map[int]*loss

func (t tally) add(room audience.Room, count int) {
	known := t[room.Place]
	if known == nil {
		known = &loss{room: room}
		t[room.Place] = known
	}
	known.count += count
}

func (t tally) merge(other tally) {
	for _, known := range other {
		t.add(known.room, known.count)
	}
}

func (t tally) reports(event func(count int) contracts.Event) []report {
	reports := make([]report, 0, len(t))
	for _, known := range t {
		reports = append(reports, report{room: known.room, event: event(known.count), count: known.count})
	}
	return reports
}
