package state

import (
	"errors"
	"maps"
	"slices"
)

// ErrSalonInUse reports that a salon is already held by a session, a channel or another gateway of the session.
var ErrSalonInUse = errors.New("the salon is already used by a session")

// FollowSessionGateway binds kind to session at level in the salon it was given, which must not be in use elsewhere. openedAt is the RFC 3339 instant the host opened that salon, empty when it opened none.
func (s *State) FollowSessionGateway(session, kind, level, salon, openedAt string, transfer bool) (bool, error) {
	return s.bindGatewaySalon(session, salonBinding{kind: kind, level: level, salon: salon, openedAt: openedAt, transfer: transfer})
}

// AdoptSessionGateway binds kind to session at level in a salon it did not open, failing with ErrSalonInUse when it is taken.
func (s *State) AdoptSessionGateway(session, kind, level, salon string) (bool, error) {
	return s.bindGatewaySalon(session, salonBinding{kind: kind, level: level, salon: salon, adopted: true})
}

type salonBinding struct {
	kind     string
	level    string
	salon    string
	openedAt string
	transfer bool
	adopted  bool
}

func (s *State) bindGatewaySalon(session string, binding salonBinding) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return false, nil
	}
	if binding.salon != "" && s.salonOccupiedLocked(binding.salon, session, binding.kind) {
		return false, ErrSalonInUse
	}
	return true, s.rebindGatewaysLocked(idx, binding.applyTo)
}

func (b salonBinding) applyTo(sess *Session) {
	if b.transfer {
		b.releaseOtherGateways(sess)
	} else if !slices.Contains(sess.Gateways, b.kind) {
		sess.Gateways = append(slices.Clone(sess.Gateways), b.kind)
	}
	sess.NotifyLevels = withKindValue(sess.NotifyLevels, b.kind, b.level)
	if b.salon != "" {
		b.occupySalon(sess)
	}
}

func (b salonBinding) releaseOtherGateways(sess *Session) {
	sess.Gateways = []string{b.kind}
	sess.NotifyLevels = nil
	sess.Salons = keepSalon(sess.Salons, b.kind)
	sess.GatewayOpenedAt = keepSalon(sess.GatewayOpenedAt, b.kind)
	sess.AdoptedSalons = slices.DeleteFunc(slices.Clone(sess.AdoptedSalons), func(bound string) bool { return bound != b.kind })
}

func (b salonBinding) occupySalon(sess *Session) {
	sess.Salons = withKindValue(sess.Salons, b.kind, b.salon)
	sess.AdoptedSalons = slices.DeleteFunc(slices.Clone(sess.AdoptedSalons), func(bound string) bool { return bound == b.kind })
	openedAts := maps.Clone(sess.GatewayOpenedAt)
	delete(openedAts, b.kind)
	sess.GatewayOpenedAt = openedAts
	if b.adopted {
		sess.AdoptedSalons = append(sess.AdoptedSalons, b.kind)
	} else if b.openedAt != "" {
		sess.GatewayOpenedAt = withKindValue(openedAts, b.kind, b.openedAt)
	}
}

func withKindValue(entries map[string]string, key, value string) map[string]string {
	extended := make(map[string]string, len(entries)+1)
	maps.Copy(extended, entries)
	extended[key] = value
	return extended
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
		sess.AdoptedSalons = slices.DeleteFunc(slices.Clone(sess.AdoptedSalons), func(bound string) bool { return bound == kind })
		openedAts := maps.Clone(sess.GatewayOpenedAt)
		delete(openedAts, kind)
		sess.GatewayOpenedAt = openedAts
	})
}

func (s *State) rebindGatewaysLocked(idx int, change func(sess *Session)) error {
	session := s.Sessions[idx].Name
	previousGateways := slices.Clone(s.Sessions[idx].Gateways)
	previousLevels := maps.Clone(s.Sessions[idx].NotifyLevels)
	previousSalons := maps.Clone(s.Sessions[idx].Salons)
	previousAdopted := slices.Clone(s.Sessions[idx].AdoptedSalons)
	previousCursors := slices.Clone(s.Sessions[idx].ReadCursors)
	previousOpenedAts := maps.Clone(s.Sessions[idx].GatewayOpenedAt)
	change(&s.Sessions[idx])
	s.Sessions[idx].ReadCursors = liveReadCursors(&s.Sessions[idx])
	if slices.Equal(previousGateways, s.Sessions[idx].Gateways) && maps.Equal(previousLevels, s.Sessions[idx].NotifyLevels) && maps.Equal(previousSalons, s.Sessions[idx].Salons) && slices.Equal(previousAdopted, s.Sessions[idx].AdoptedSalons) && maps.Equal(previousOpenedAts, s.Sessions[idx].GatewayOpenedAt) && slices.EqualFunc(previousCursors, s.Sessions[idx].ReadCursors, ReadCursor.equal) {
		return nil
	}
	return s.saveOrRevertLocked(func() {
		if idx, ok := s.sessionIndexLocked(session); ok {
			s.Sessions[idx].Gateways = previousGateways
			s.Sessions[idx].NotifyLevels = previousLevels
			s.Sessions[idx].Salons = previousSalons
			s.Sessions[idx].AdoptedSalons = previousAdopted
			s.Sessions[idx].GatewayOpenedAt = previousOpenedAts
			s.Sessions[idx].ReadCursors = previousCursors
		}
	})
}

func (s *State) salonOccupiedLocked(salon, session, kind string) bool {
	for i := range s.Sessions {
		sess := &s.Sessions[i]
		if sess.ChannelID == salon {
			return true
		}
		for usedKind, used := range sess.Salons {
			if used == salon && (sess.Name != session || usedKind != kind) {
				return true
			}
		}
	}
	return false
}
