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

// GatewayDefaults is what a new session binds to and how approval questions are asked; Chosen is false until surfaces are saved.
type GatewayDefaults struct {
	Surfaces []string
	Chosen   bool
	Ask      noticeroute.Ask
}

// DefaultGateways returns the gateway defaults as they stand now.
func (s *State) DefaultGateways() GatewayDefaults {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gatewayDefaultsLocked()
}

// ChangeDefaultGateways computes the next gateway defaults from the current ones under the state lock and saves them in one write; a failed save leaves both the surfaces and the approval setting as they were.
func (s *State) ChangeDefaultGateways(change func(GatewayDefaults) GatewayDefaults) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := change(s.gatewayDefaultsLocked())
	previousSurfaces, previousAsk := s.DefaultSurfaces, s.RouteAsk
	if next.Chosen {
		chosen := slices.Clone(next.Surfaces)
		s.DefaultSurfaces = &chosen
	}
	s.RouteAsk = string(next.Ask)
	return s.saveOrRevertLocked(func() {
		s.DefaultSurfaces, s.RouteAsk = previousSurfaces, previousAsk
	})
}

func (s *State) gatewayDefaultsLocked() GatewayDefaults {
	defaults := GatewayDefaults{Ask: s.noticePolicyLocked().Ask}
	if s.DefaultSurfaces != nil {
		defaults.Surfaces, defaults.Chosen = slices.Clone(*s.DefaultSurfaces), true
	}
	return defaults
}

func (s *State) noticePolicyLocked() noticeroute.Policy {
	ask, known := noticeroute.ParseAsk(s.RouteAsk)
	if !known {
		ask = noticeroute.AskEverywhere
	}
	return noticeroute.Policy{Ask: ask, Off: s.NoticeOff, Cut: placeCutsByPlace(s.PlaceCuts)}
}
