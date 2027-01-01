package state

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

// NoticePolicy returns the notice routes as they stand now.
func (s *State) NoticePolicy() noticeroute.Policy {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.noticePolicyLocked()
}

// ChangeNoticePolicy computes the next routes from the current ones under the state lock and saves them; a failed save leaves them as they were.
func (s *State) ChangeNoticePolicy(change func(noticeroute.Policy) noticeroute.Policy) (noticeroute.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := change(s.noticePolicyLocked())
	previousAsk, previousOff := s.RouteAsk, s.NoticeOff
	s.RouteAsk, s.NoticeOff = string(next.Ask), next.Off
	err := s.saveOrRevertLocked(func() {
		s.RouteAsk, s.NoticeOff = previousAsk, previousOff
	})
	if err != nil {
		return noticeroute.Policy{}, err
	}
	return next, nil
}

// DefaultGatewaySurfaces returns the gateway kinds a new session binds to, and false when no choice was saved.
func (s *State) DefaultGatewaySurfaces() ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.DefaultSurfaces == nil {
		return nil, false
	}
	return slices.Clone(*s.DefaultSurfaces), true
}

// SaveDefaultGatewaySurfaces stores the gateway kinds a new session binds to; a failed save leaves the saved choice as it was.
func (s *State) SaveDefaultGatewaySurfaces(surfaces []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.DefaultSurfaces
	chosen := slices.Clone(surfaces)
	s.DefaultSurfaces = &chosen
	return s.saveOrRevertLocked(func() {
		s.DefaultSurfaces = previous
	})
}

func (s *State) noticePolicyLocked() noticeroute.Policy {
	ask, known := noticeroute.ParseAsk(s.RouteAsk)
	if !known {
		ask = noticeroute.AskEverywhere
	}
	return noticeroute.Policy{Ask: ask, Off: s.NoticeOff}
}
