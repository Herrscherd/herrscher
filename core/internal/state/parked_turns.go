package state

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ParkedTurn is a human turn refused by a budget cap, kept with what is needed to relaunch it as it arrived.
type ParkedTurn struct {
	ID            string          `json:"id"`
	Event         contracts.Event `json:"event"`
	OriginGateway string          `json:"originGateway"`
	OriginID      string          `json:"originId"`
	MessageID     string          `json:"messageId,omitempty"`
	Refusal       PauseReason     `json:"refusal"`
}

// ParkedTurns returns the turns kept for name in arrival order.
func (s *State) ParkedTurns(name string) []ParkedTurn {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return nil
	}
	return slices.Clone(s.Sessions[idx].ParkedTurns)
}

// HasParkedRefusal reports whether any kept turn was refused for reason.
func (s *State) HasParkedRefusal(reason PauseReason) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if slices.ContainsFunc(s.Sessions[idx].ParkedTurns, func(turn ParkedTurn) bool { return turn.Refusal == reason }) {
			return true
		}
	}
	return false
}

// AddParkedTurn keeps turn at the end of name's list and reports whether it is kept. A turn already kept under the same ID only has its refusal updated, and a new one is refused once the list holds limit turns.
func (s *State) AddParkedTurn(name string, turn ParkedTurn, limit int) (bool, error) {
	kept := false
	err := s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		previous := s.Sessions[idx].ParkedTurns
		if position := slices.IndexFunc(previous, sameParkedTurn(turn.ID)); position >= 0 {
			kept = true
			if previous[position].Refusal == turn.Refusal {
				return nil, false
			}
			next := slices.Clone(previous)
			next[position].Refusal = turn.Refusal
			s.Sessions[idx].ParkedTurns = next
			return s.restoreParkedTurns(name, previous), true
		}
		if len(previous) >= limit {
			return nil, false
		}
		kept = true
		s.Sessions[idx].ParkedTurns = append(slices.Clone(previous), turn)
		return s.restoreParkedTurns(name, previous), true
	})
	if err != nil {
		return false, err
	}
	return kept, nil
}

// DropParkedTurn removes the turn kept under parkID and reports whether there was one.
func (s *State) DropParkedTurn(name, parkID string) (bool, error) {
	dropped := false
	err := s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		previous := s.Sessions[idx].ParkedTurns
		position := slices.IndexFunc(previous, sameParkedTurn(parkID))
		if position < 0 {
			return nil, false
		}
		dropped = true
		s.Sessions[idx].ParkedTurns = slices.Delete(slices.Clone(previous), position, position+1)
		return s.restoreParkedTurns(name, previous), true
	})
	if err != nil {
		return false, err
	}
	return dropped, nil
}

// EditParkedTurn replaces the event kept under parkID and reports whether there was one.
func (s *State) EditParkedTurn(name, parkID string, event contracts.Event) (bool, error) {
	edited := false
	err := s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		previous := s.Sessions[idx].ParkedTurns
		position := slices.IndexFunc(previous, sameParkedTurn(parkID))
		if position < 0 {
			return nil, false
		}
		edited = true
		next := slices.Clone(previous)
		next[position].Event = event
		s.Sessions[idx].ParkedTurns = next
		return s.restoreParkedTurns(name, previous), true
	})
	if err != nil {
		return false, err
	}
	return edited, nil
}

func (s *State) restoreParkedTurns(name string, previous []ParkedTurn) func() {
	return func() {
		if idx, ok := s.sessionIndexLocked(name); ok {
			s.Sessions[idx].ParkedTurns = previous
		}
	}
}

func sameParkedTurn(id string) func(ParkedTurn) bool {
	return func(turn ParkedTurn) bool { return turn.ID == id }
}
