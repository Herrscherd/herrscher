package state

import (
	"cmp"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

type placeCut struct {
	Surface string               `json:"surface"`
	Project string               `json:"project"`
	Streams []noticeroute.Stream `json:"streams"`
}

// ChangePlaceRoutes computes the next place cuts from the current policy under the state lock and saves them; a failed save leaves them as they were.
func (s *State) ChangePlaceRoutes(change func(noticeroute.Policy) noticeroute.Policy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := change(s.noticePolicyLocked())
	previous := s.PlaceCuts
	s.PlaceCuts = placeCutsOf(next.Cut)
	return s.saveOrRevertLocked(func() {
		s.PlaceCuts = previous
	})
}

func placeCutsOf(cuts map[noticeroute.Place][]noticeroute.Stream) []placeCut {
	var out []placeCut
	for place, streams := range cuts {
		out = append(out, placeCut{Surface: place.Surface, Project: place.Project, Streams: slices.Clone(streams)})
	}
	slices.SortFunc(out, func(left, right placeCut) int {
		return cmp.Or(cmp.Compare(left.Surface, right.Surface), cmp.Compare(left.Project, right.Project))
	})
	return out
}

func placeCutsByPlace(cuts []placeCut) map[noticeroute.Place][]noticeroute.Stream {
	if len(cuts) == 0 {
		return nil
	}
	byPlace := make(map[noticeroute.Place][]noticeroute.Stream, len(cuts))
	for _, cut := range cuts {
		byPlace[noticeroute.Place{Surface: cut.Surface, Project: cut.Project}] = slices.Clone(cut.Streams)
	}
	return byPlace
}
