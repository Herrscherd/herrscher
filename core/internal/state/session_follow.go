package state

import (
	"maps"
	"slices"
)

// FollowSessionGateway binds kind to session at level, in the salon it was given. With transfer, kind becomes the only bound gateway, and every other one is released with its salon. It reports false when the session does not exist.
func (s *State) FollowSessionGateway(session, kind, level, salon string, transfer bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return false, nil
	}
	return true, s.rebindGatewaysLocked(idx, func(sess *Session) {
		levels := maps.Clone(sess.NotifyLevels)
		if levels == nil {
			levels = make(map[string]string)
		}
		salons := maps.Clone(sess.Salons)
		if salons == nil {
			salons = make(map[string]string)
		}
		levels[kind] = level
		if transfer {
			sess.Gateways = []string{kind}
			levels = map[string]string{kind: level}
			salons = keepSalon(salons, kind)
		} else if !slices.Contains(sess.Gateways, kind) {
			sess.Gateways = append(slices.Clone(sess.Gateways), kind)
		}
		if salon != "" {
			salons[kind] = salon
		}
		sess.NotifyLevels = levels
		sess.Salons = salons
	})
}

func keepSalon(salons map[string]string, kind string) map[string]string {
	kept := make(map[string]string, 1)
	if salon := salons[kind]; salon != "" {
		kept[kind] = salon
	}
	return kept
}

// UnfollowSessionGateway releases kind and its salon from session, reporting false when the session does not exist or kind is not bound to it.
func (s *State) UnfollowSessionGateway(session, kind string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok || !slices.Contains(s.Sessions[idx].Gateways, kind) {
		return false, nil
	}
	return true, s.rebindGatewaysLocked(idx, func(sess *Session) {
		sess.Gateways = slices.DeleteFunc(slices.Clone(sess.Gateways), func(bound string) bool { return bound == kind })
		levels := maps.Clone(sess.NotifyLevels)
		delete(levels, kind)
		sess.NotifyLevels = levels
		salons := maps.Clone(sess.Salons)
		delete(salons, kind)
		sess.Salons = salons
	})
}

func (s *State) rebindGatewaysLocked(idx int, change func(sess *Session)) error {
	session := s.Sessions[idx].Name
	previousGateways := slices.Clone(s.Sessions[idx].Gateways)
	previousLevels := maps.Clone(s.Sessions[idx].NotifyLevels)
	previousSalons := maps.Clone(s.Sessions[idx].Salons)
	change(&s.Sessions[idx])
	if slices.Equal(previousGateways, s.Sessions[idx].Gateways) && maps.Equal(previousLevels, s.Sessions[idx].NotifyLevels) && maps.Equal(previousSalons, s.Sessions[idx].Salons) {
		return nil
	}
	return s.saveOrRevertLocked(func() {
		if idx, ok := s.sessionIndexLocked(session); ok {
			s.Sessions[idx].Gateways = previousGateways
			s.Sessions[idx].NotifyLevels = previousLevels
			s.Sessions[idx].Salons = previousSalons
		}
	})
}
