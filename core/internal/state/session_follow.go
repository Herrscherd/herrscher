package state

import (
	"maps"
	"slices"
)

// FollowSessionGateway binds kind to session at level. With transfer, kind becomes the only bound gateway, and every other one is released. It reports false when the session does not exist.
func (s *State) FollowSessionGateway(session, kind, level string, transfer bool) (bool, error) {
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
		levels[kind] = level
		if transfer {
			sess.Gateways = []string{kind}
			levels = map[string]string{kind: level}
		} else if !slices.Contains(sess.Gateways, kind) {
			sess.Gateways = append(slices.Clone(sess.Gateways), kind)
		}
		sess.NotifyLevels = levels
	})
}

// UnfollowSessionGateway releases kind from session, reporting false when the session does not exist or kind is not bound to it.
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
	})
}

func (s *State) rebindGatewaysLocked(idx int, change func(sess *Session)) error {
	session := s.Sessions[idx].Name
	previousGateways := slices.Clone(s.Sessions[idx].Gateways)
	previousLevels := maps.Clone(s.Sessions[idx].NotifyLevels)
	change(&s.Sessions[idx])
	if slices.Equal(previousGateways, s.Sessions[idx].Gateways) && maps.Equal(previousLevels, s.Sessions[idx].NotifyLevels) {
		return nil
	}
	return s.saveOrRevertLocked(func() {
		if idx, ok := s.sessionIndexLocked(session); ok {
			s.Sessions[idx].Gateways = previousGateways
			s.Sessions[idx].NotifyLevels = previousLevels
		}
	})
}
