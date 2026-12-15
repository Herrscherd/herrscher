package state

import (
	"maps"
	"slices"
)

// FollowSessionGateway binds kind to session at level. With transfer, kind becomes the only bound gateway, and every other one is released. It reports false when the session does not exist, or when kind is already bound at that level and nothing changes.
func (s *State) FollowSessionGateway(session, kind, level string, transfer bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return false, nil
	}
	sess := &s.Sessions[idx]
	previousGateways := slices.Clone(sess.Gateways)
	previousLevels := maps.Clone(sess.NotifyLevels)
	if transfer {
		sess.Gateways = []string{kind}
		sess.NotifyLevels = nil
	} else if !slices.Contains(sess.Gateways, kind) {
		sess.Gateways = append(sess.Gateways, kind)
	}
	if sess.NotifyLevels == nil {
		sess.NotifyLevels = map[string]string{}
	}
	sess.NotifyLevels[kind] = level
	if slices.Equal(previousGateways, sess.Gateways) && maps.Equal(previousLevels, sess.NotifyLevels) {
		return true, nil
	}
	return true, s.saveOrRevertLocked(func() {
		idx, ok := s.sessionIndexLocked(session)
		if ok {
			s.Sessions[idx].Gateways = previousGateways
			s.Sessions[idx].NotifyLevels = previousLevels
		}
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
	previousGateways := slices.Clone(s.Sessions[idx].Gateways)
	previousLevels := maps.Clone(s.Sessions[idx].NotifyLevels)
	s.Sessions[idx].Gateways = slices.DeleteFunc(s.Sessions[idx].Gateways, func(bound string) bool { return bound == kind })
	delete(s.Sessions[idx].NotifyLevels, kind)
	return true, s.saveOrRevertLocked(func() {
		idx, ok := s.sessionIndexLocked(session)
		if ok {
			s.Sessions[idx].Gateways = previousGateways
			s.Sessions[idx].NotifyLevels = previousLevels
		}
	})
}
