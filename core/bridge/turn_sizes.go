package bridge

import contracts "github.com/Herrscherd/herrscher-contracts"

type turnSizes struct {
	parts []contracts.InjectedPart
}

func (s *turnSizes) remember(parts []contracts.InjectedPart) {
	if s != nil {
		s.parts = parts
	}
}

func (s *turnSizes) last() []contracts.InjectedPart {
	if s == nil {
		return nil
	}
	return s.parts
}
